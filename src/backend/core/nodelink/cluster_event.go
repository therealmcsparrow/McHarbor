// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"
)

// clusterEventClaimPath is the signed path of a broadcast cluster event, distinct from every
// other hop's so a signature for one can never be replayed as another.
const clusterEventClaimPath = "/cluster-event"

// clusterEventRoute is where a node accepts a cluster event another node broadcast.
const clusterEventRoute = "/api/internal/node/cluster-event"

// maxClusterEvent bounds one event body; an event is an envelope of a few fields, and the
// limit keeps it well inside what the signature hashes.
const maxClusterEvent = 64 << 10

// clusterEventServeTimeout bounds the receiver, which only decodes and queues the event.
const clusterEventServeTimeout = 5 * time.Second

// ClusterEventReceiver takes a cluster event another node sent; from is the node the
// signature proved, never a value read from the body. The link carries opaque bytes, so it
// never learns what the event means.
type ClusterEventReceiver interface {
	ReceiveClusterEvent(ctx context.Context, from string, msg []byte) error
}

type eventReceiverBox struct{ r ClusterEventReceiver }

// SetClusterEventReceiver installs what delivers the events other nodes broadcast here;
// until it is set the hop answers 503.
func (l *Link) SetClusterEventReceiver(r ClusterEventReceiver) {
	if l == nil {
		return
	}
	l.eventReceiver.Store(&eventReceiverBox{r: r})
}

func (l *Link) clusterEventReceiver() ClusterEventReceiver {
	if b := l.eventReceiver.Load(); b != nil {
		return b.r
	}
	return nil
}

// BroadcastClusterEvent posts msg, signed, to every other live node at once and waits for
// them all. A node with no other live peer has no one to tell and returns nil, so a single
// node behaves exactly as it did before the hop existed.
func (l *Link) BroadcastClusterEvent(ctx context.Context, msg []byte) error {
	if l == nil {
		return nil
	}
	source, _, _ := l.triggerWiring()
	if source == nil {
		return nil
	}
	if len(msg) > maxClusterEvent {
		return fmt.Errorf("nodelink: a cluster event of %d bytes exceeds the %d byte limit", len(msg), maxClusterEvent)
	}
	peers, err := l.livePeers(ctx, source)
	if err != nil {
		return fmt.Errorf("nodelink: listing peers for a cluster event: %w", err)
	}
	targets := orderPeers(peers, l.NodeID(), "")
	if len(targets) == 0 {
		return nil
	}
	if l.signer == nil {
		return fmt.Errorf("%w: no shared secret to sign the cluster event with", ErrCannotForward)
	}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, peer := range targets {
		wg.Add(1)
		// goroutine lifecycle: one per peer, bounded by ctx, joined by wg before return.
		go func() {
			defer wg.Done()
			errs[i] = l.sendClusterEvent(ctx, peer, msg)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		l.forgetPeers()
		return err
	}
	return nil
}

// sendClusterEvent posts one signed event to peer; only a 204 counts as delivered.
func (l *Link) sendClusterEvent(ctx context.Context, peer Peer, msg []byte) error {
	if err := l.checkPeerURL(peer.NodeID, peer.AdvertiseURL); err != nil {
		return err
	}
	target := strings.TrimRight(strings.TrimSpace(peer.AdvertiseURL), "/") + clusterEventRoute
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(msg))
	if err != nil {
		return fmt.Errorf("node %s: building the request: %w", peer.NodeID, err)
	}
	req.ContentLength = int64(len(msg))
	req.Header.Set("Content-Type", "application/octet-stream")
	sum := sha256.Sum256(msg)
	if err := l.signer.Sign(req, Claims{Hop: HopClusterEvent, NodeID: l.NodeID(), Audience: peer.NodeID,
		Method: http.MethodPost, Path: clusterEventClaimPath}, xid.New().String(), hex.EncodeToString(sum[:])); err != nil {
		return fmt.Errorf("node %s: %w", peer.NodeID, err)
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return fmt.Errorf("node %s: %w", peer.NodeID, err)
	}
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("node %s refused the cluster event: %s", peer.NodeID, tunnelRefusal(resp))
	}
	closeQuietly(resp.Body)
	return nil
}

// ServeClusterEvent accepts a cluster event another node broadcast. A browser is refused
// first; then anything whose HMAC over its headers and claimed digest does not verify, or
// whose signing node is not live, so the body is read only for an authenticated peer.
func (l *Link) ServeClusterEvent(w http.ResponseWriter, r *http.Request) {
	if refuseBrowser(w, r) {
		return
	}
	if l == nil || l.signer == nil {
		refuse(w, http.StatusServiceUnavailable, "this node has no shared secret and cannot verify a cluster event")
		return
	}
	receiver := l.clusterEventReceiver()
	if receiver == nil {
		refuse(w, http.StatusServiceUnavailable, "this node does not take cluster events yet")
		return
	}
	if l.refusePlaintext(w, r, HopClusterEvent) {
		return
	}
	claims, err := l.signer.Authenticate(r, HopClusterEvent, "", l.NodeID())
	if err != nil {
		l.refuseUnverified(w, r, HopClusterEvent, err)
		return
	}
	if claims.Method != http.MethodPost || claims.Path != clusterEventClaimPath || r.Header.Get(HeaderBodyDigest) == streamDigest {
		l.logRefusal(HopClusterEvent, fmt.Errorf("%w: not signed as a cluster event", ErrBadSignature), claims.NodeID)
		refuse(w, http.StatusUnauthorized, "the node signature is not valid")
		return
	}
	if !l.admitVerified(w, r, HopClusterEvent, claims.NodeID) {
		return
	}
	if r.ContentLength < 0 || r.ContentLength > maxClusterEvent {
		refuse(w, http.StatusRequestEntityTooLarge, "a cluster event must declare a length of at most 64 KiB")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxClusterEvent))
	if err != nil {
		refuse(w, http.StatusRequestEntityTooLarge, "the cluster event could not be read")
		return
	}
	if err := l.signer.Accept(r, raw); err != nil {
		l.logRefusal(HopClusterEvent, err, claims.NodeID)
		refuse(w, http.StatusUnauthorized, "the node signature is not valid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), clusterEventServeTimeout)
	defer cancel()
	if err := receiver.ReceiveClusterEvent(ctx, claims.NodeID, raw); err != nil {
		l.logger.Warn("nodelink: a cluster event was not accepted", "peer", clipLogged(claims.NodeID), "error", err)
		refuse(w, http.StatusBadRequest, "the cluster event was not accepted")
		return
	}
	w.Header().Set(HeaderExecuted, l.NodeID())
	w.WriteHeader(http.StatusNoContent)
}
