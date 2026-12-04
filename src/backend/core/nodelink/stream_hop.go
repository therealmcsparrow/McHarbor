// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rs/xid"
)

// streamRoute is where a node serves a registered stream hop; the hop and key follow it.
const streamRoute = "/api/internal/node/stream/"

// streamClaimPrefix is the signed path of a stream read; hop and key follow it, so a signature
// for one hop or key can never fetch another.
const streamClaimPrefix = "/stream/"

// maxStreamSize bounds one streamed object; a source refusing larger is the module's call.
const maxStreamSize = 1 << 30

// streamHeaderTimeout bounds connecting and receiving the reply head of a fetch; it is lifted
// once headers arrive, so a large body may take as long as the caller's own context allows.
var streamHeaderTimeout = 15 * time.Second

// The reply head carries the object's length and SHA-256 as signed inner headers, so the
// asking node checks the streamed bytes before it hands on the last of them.
const (
	headerStreamLength = HeaderInnerPrefix + "Stream-Length"
	headerStreamSHA256 = HeaderInnerPrefix + "Stream-Sha256"
)

var (
	streamHopPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	streamKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)
)

// reservedHops are the link's own hops; a stream hop may not take one of their names, so a
// stream budget or refusal log never merges with a built-in route's.
var reservedHops = map[string]bool{
	HopAgentRPC: true, HopAgentStream: true, HopStats: true, HopWorkflowTrigger: true, HopClusterEvent: true,
}

// ErrStreamNotFound is what a StreamSource returns for a key it will not serve, whatever the
// reason; the hop answers 404 and the asking node gets this error back.
var ErrStreamNotFound = errors.New("nodelink: the serving node has no such stream to serve")

// ErrStreamNodeDown means the serving node is not live, could not be reached, or sent no reply
// head within the header deadline.
var ErrStreamNodeDown = errors.New("nodelink: the node serving the stream is not reachable")

// ErrStreamHopRegistered refuses a second registration of a hop name, so two modules can never
// share one route, budget and signature domain by accident.
var ErrStreamHopRegistered = errors.New("nodelink: the stream hop is already registered")

// ErrStreamHopInvalid refuses a registration with a malformed or reserved name, no source or no
// positive rate, and a fetch naming a malformed hop or key.
var ErrStreamHopInvalid = errors.New("nodelink: invalid stream hop registration or request")

// ErrNoLink is what a registration on a nil link returns: a single node has no peers to serve.
var ErrNoLink = errors.New("nodelink: this node has no node link")

// Stream is one object a serving node opens for the asking node, with its exact size and
// hex SHA-256, which the reply head signs.
type Stream struct {
	Body   io.ReadCloser
	Size   int64
	SHA256 string
}

// StreamSource opens key for the node the signature proved (from); it decides whether that node
// may have it, and the link carries the bytes without knowing what they are.
type StreamSource interface {
	OpenStream(ctx context.Context, from, key string) (Stream, error)
}

type streamHop struct {
	src  StreamSource
	rate int
}

// RegisterStreamHop makes hop servable by this node from src, budgeted at ratePerMin requests
// per verified peer node. A hop is registered once; nothing registered means every request 404s.
func (l *Link) RegisterStreamHop(hop string, src StreamSource, ratePerMin int) error {
	if l == nil {
		return ErrNoLink
	}
	if !streamHopPattern.MatchString(hop) || reservedHops[hop] || src == nil || ratePerMin <= 0 {
		return fmt.Errorf("%w: hop %q", ErrStreamHopInvalid, clipLogged(hop))
	}
	l.hopsMu.Lock()
	defer l.hopsMu.Unlock()
	if _, taken := l.streamHops[hop]; taken {
		return fmt.Errorf("%w: %q", ErrStreamHopRegistered, hop)
	}
	if l.streamHops == nil {
		l.streamHops = map[string]streamHop{}
	}
	l.streamHops[hop] = streamHop{src: src, rate: ratePerMin}
	return nil
}

// StreamHopRate is the per-node budget hop was registered with; false for an unregistered hop,
// which admission must refuse rather than admit unbudgeted.
func (l *Link) StreamHopRate(hop string) (int, bool) {
	h, ok := l.streamHop(hop)
	return h.rate, ok
}

func (l *Link) streamHop(hop string) (streamHop, bool) {
	if l == nil {
		return streamHop{}, false
	}
	l.hopsMu.RLock()
	defer l.hopsMu.RUnlock()
	h, ok := l.streamHops[hop]
	return h, ok
}

// livePeer returns nodeID's advertised address when it is another live node, forcing at most
// one fresh registry read on a miss, as admission does.
func (l *Link) livePeer(ctx context.Context, nodeID string) (Peer, error) {
	source, _, _ := l.triggerWiring()
	if source == nil {
		return Peer{}, errRegistryNotLoaded
	}
	if nodeID == "" || nodeID == l.NodeID() {
		return Peer{}, fmt.Errorf("nodelink: %q is not another node", clipLogged(nodeID))
	}
	find := func() (Peer, bool, error) {
		peers, err := l.livePeers(ctx, source)
		if err != nil {
			return Peer{}, false, fmt.Errorf("nodelink: reading the instance registry: %w", err)
		}
		for _, p := range peers {
			if p.NodeID == nodeID {
				return p, true, nil
			}
		}
		return Peer{}, false, nil
	}
	p, ok, err := find()
	if err == nil && !ok && l.claimPeerRefresh() {
		l.forgetPeers()
		p, ok, err = find()
	}
	if err != nil {
		return Peer{}, err
	}
	if !ok {
		return Peer{}, fmt.Errorf("%w: %q", ErrUnknownNode, clipLogged(nodeID))
	}
	return p, nil
}

// FetchStream reads key on hop from nodeID and returns its signed size. Connecting and the reply
// head share one deadline; the body fails its last read, withholding the final bytes, when what
// arrived does not hash to the digest the serving node signed.
func (l *Link) FetchStream(ctx context.Context, nodeID, hop, key string) (io.ReadCloser, int64, error) {
	if l == nil || !l.CanForward() {
		return nil, 0, fmt.Errorf("%w: no shared secret or advertise address to fetch a stream with", ErrCannotForward)
	}
	if !streamHopPattern.MatchString(hop) || reservedHops[hop] || !streamKeyPattern.MatchString(key) {
		return nil, 0, fmt.Errorf("%w: hop %q", ErrStreamHopInvalid, clipLogged(hop))
	}
	peer, err := l.livePeer(ctx, nodeID)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %w", ErrStreamNodeDown, err)
	}
	if err := l.checkPeerURL(peer.NodeID, peer.AdvertiseURL); err != nil {
		return nil, 0, err
	}
	target := strings.TrimRight(strings.TrimSpace(peer.AdvertiseURL), "/") + streamRoute + url.PathEscape(hop) + "/" + url.PathEscape(key)
	fetchCtx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, target, nil)
	if err != nil {
		cancel()
		return nil, 0, fmt.Errorf("nodelink: building the stream request: %w", err)
	}
	nonce := xid.New().String()
	if err := l.signer.Sign(req, Claims{Hop: hop, NodeID: l.NodeID(), Audience: peer.NodeID, Method: http.MethodGet,
		Path: streamClaimPrefix + hop + "/" + key}, nonce, emptyDigest()); err != nil {
		cancel()
		return nil, 0, fmt.Errorf("nodelink: signing the %s read for node %s: %w", hop, peer.NodeID, err)
	}
	headDeadline := time.AfterFunc(streamHeaderTimeout, cancel)
	resp, err := l.client.Do(req)
	if !headDeadline.Stop() {
		if err == nil {
			closeQuietly(resp.Body)
		}
		cancel()
		l.forgetPeers()
		return nil, 0, fmt.Errorf("%w: node %s sent no reply head within %s", ErrStreamNodeDown, peer.NodeID, streamHeaderTimeout)
	}
	if err != nil {
		cancel()
		l.forgetPeers()
		return nil, 0, fmt.Errorf("%w: node %s: %w", ErrStreamNodeDown, peer.NodeID, err)
	}
	body, size, err := l.acceptStreamHead(resp, peer.NodeID, hop, nonce)
	if err != nil {
		cancel()
		return nil, 0, err
	}
	return &verifiedBody{body: body, cancel: cancel, h: sha256.New(), want: headerValue(resp, headerStreamSHA256), left: size}, size, nil
}

// acceptStreamHead checks a stream reply's status, signature, length and digest, closing the
// body on any refusal.
func (l *Link) acceptStreamHead(resp *http.Response, peerID, hop, nonce string) (io.ReadCloser, int64, error) {
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		closeQuietly(resp.Body)
		return nil, 0, fmt.Errorf("%w: node %s, hop %s", ErrStreamNotFound, peerID, hop)
	default:
		refusal := tunnelRefusal(resp)
		return nil, 0, fmt.Errorf("%w: node %s refused the %s read: %s", ErrStreamNodeDown, peerID, hop, refusal)
	}
	if !l.signer.VerifyReplyHead(resp.Header.Get(HeaderReplySignature), l.NodeID(), peerID, nonce, resp.Header) {
		closeQuietly(resp.Body)
		return nil, 0, fmt.Errorf("%w: node %s sent a stream that is not signed for this request", ErrBadSignature, peerID)
	}
	size, err := strconv.ParseInt(strings.TrimSpace(resp.Header.Get(headerStreamLength)), 10, 64)
	if err != nil || size < 0 || size > maxStreamSize || len(headerValue(resp, headerStreamSHA256)) != sha256.Size*2 {
		closeQuietly(resp.Body)
		return nil, 0, fmt.Errorf("nodelink: node %s sent a stream without a valid length and digest", peerID)
	}
	return resp.Body, size, nil
}

func headerValue(resp *http.Response, name string) string {
	return strings.ToLower(strings.TrimSpace(resp.Header.Get(name)))
}

// verifiedBody hands on exactly the signed number of bytes and checks their digest before the
// read that would deliver the last of them, so a tampered stream never arrives whole.
type verifiedBody struct {
	body   io.ReadCloser
	cancel context.CancelFunc
	h      hash.Hash
	want   string
	left   int64
	err    error
}

func (v *verifiedBody) Read(p []byte) (int, error) {
	if v.err != nil {
		return 0, v.err
	}
	if v.left == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > v.left {
		p = p[:v.left]
	}
	n, err := v.body.Read(p)
	if n > 0 {
		v.h.Write(p[:n])
		v.left -= int64(n)
		if v.left == 0 && subtle.ConstantTimeCompare([]byte(hex.EncodeToString(v.h.Sum(nil))), []byte(v.want)) != 1 {
			v.err = fmt.Errorf("%w: the stream does not match its signed digest", ErrBadSignature)
			return 0, v.err
		}
		return n, nil
	}
	if errors.Is(err, io.EOF) {
		v.err = io.ErrUnexpectedEOF
		return 0, v.err
	}
	return 0, err
}

// Close ends the read and releases the fetch's context.
func (v *verifiedBody) Close() error {
	err := v.body.Close()
	v.cancel()
	return err
}

// ServeStream serves key on hop to the node that signed for it. A browser is refused first;
// then plain http, anything not signed for this hop and key, an unregistered hop, a signing node
// that is not live or is over the hop's budget, and a replayed nonce. The source serves it once.
func (l *Link) ServeStream(w http.ResponseWriter, r *http.Request, hop, key string) {
	if refuseBrowser(w, r) {
		return
	}
	if l == nil || l.signer == nil {
		refuse(w, http.StatusServiceUnavailable, "this node has no shared secret and cannot verify a stream read")
		return
	}
	label := hop
	if !streamHopPattern.MatchString(hop) || reservedHops[hop] {
		label = "stream"
	}
	if l.refusePlaintext(w, r, label) {
		return
	}
	if label != hop || !streamKeyPattern.MatchString(key) {
		refuse(w, http.StatusNotFound, "no such stream")
		return
	}
	claims, err := l.signer.Authenticate(r, hop, "", l.NodeID())
	if err != nil {
		l.refuseUnverified(w, r, hop, err)
		return
	}
	if claims.Method != http.MethodGet || claims.Path != streamClaimPrefix+hop+"/"+key {
		l.logRefusal(hop, fmt.Errorf("%w: not signed as a read of this stream", ErrBadSignature), claims.NodeID)
		refuse(w, http.StatusUnauthorized, "the node signature is not valid")
		return
	}
	registered, ok := l.streamHop(hop)
	if !ok {
		refuse(w, http.StatusNotFound, "this node serves no such stream hop")
		return
	}
	if !l.admitVerified(w, r, hop, claims.NodeID) {
		return
	}
	if err := l.signer.AcceptEmpty(r); err != nil {
		l.logRefusal(hop, err, claims.NodeID)
		refuse(w, http.StatusUnauthorized, "the node signature is not valid")
		return
	}
	l.writeStream(w, r, hop, claims.NodeID, key, registered.src)
}

func (l *Link) writeStream(w http.ResponseWriter, r *http.Request, hop, from, key string, src StreamSource) {
	st, err := src.OpenStream(r.Context(), from, key)
	if errors.Is(err, ErrStreamNotFound) {
		refuse(w, http.StatusNotFound, "this node has no such stream to serve")
		return
	}
	if err != nil {
		l.logger.Error("nodelink: opening a stream for another node failed", "hop", hop, "peer", clipLogged(from), "error", err)
		refuse(w, http.StatusInternalServerError, "the stream could not be opened")
		return
	}
	defer closeQuietly(st.Body)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.FormatInt(st.Size, 10))
	h.Set(HeaderExecuted, l.NodeID())
	h.Set(headerStreamLength, strconv.FormatInt(st.Size, 10))
	h.Set(headerStreamSHA256, st.SHA256)
	sig, err := l.signer.SignReplyHead(from, l.NodeID(), r.Header.Get(HeaderNonce), h)
	if err != nil {
		l.logger.Error("nodelink: signing a stream reply failed", "hop", hop, "peer", clipLogged(from), "error", err)
		refuse(w, http.StatusInternalServerError, "the stream could not be signed")
		return
	}
	h.Set(HeaderReplySignature, sig)
	if _, err := io.Copy(w, io.LimitReader(st.Body, st.Size)); err != nil {
		l.logger.Warn("nodelink: streaming to another node failed", "hop", hop, "peer", clipLogged(from), "error", err)
	}
}
