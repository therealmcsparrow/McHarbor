// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// contextTransferTTL bounds how long an agent has to fetch a build context after the
// run hands it the token; the fetch is the first thing the agent does.
const contextTransferTTL = 10 * time.Minute

// contextTransferPath is the server-relative route an agent fetches a context from; the
// agent refuses an absolute URL, so the token never leaves for another host.
const contextTransferPath = "/api/builds/internal/agent-context/"

// transferIDPattern is the shape of an xid; anything else is refused before the database or
// a peer node is asked.
var transferIDPattern = regexp.MustCompile(`^[0-9a-v]{20}$`)

// contextHop is the node-link stream hop a context another node issued is fetched over.
const contextHop = "build-context"

// contextHopRate is the per-minute budget, per peer node, of context relays; each is one
// multi-platform run whose agent reached another node, so it caps a runaway peer only.
const contextHopRate = 120

// ContextRelay fetches a context another node issued and staged on its own disk; the node
// link's generic stream hop implements it. Nil on a node that cannot reach its peers.
type ContextRelay interface {
	FetchStream(ctx context.Context, nodeID, hop, key string) (io.ReadCloser, int64, error)
}

// contextTransfer is one staged context an agent may fetch once. token is set only on the
// value create returns; the database keeps its SHA-256.
type contextTransfer struct {
	id     string
	token  string
	runID  string
	nodeID string
}

// stagedContext is where the issuing node keeps a transfer's bytes; only that node knows it.
type stagedContext struct {
	path   string
	sha256 string
	size   int64
}

// contextTransfers keeps one-shot tokens in the shared database, so the agent's fetch is
// single-use on whichever node it reaches, and the staged files in this node's memory: a
// restart ends every run, so a file has nothing left to serve after one anyway.
type contextTransfers struct {
	db     *sql.DB
	nodeID string
	now    func() time.Time

	mu    sync.Mutex
	local map[string]stagedContext
}

func newContextTransfers(database *sql.DB) *contextTransfers {
	return &contextTransfers{db: database, now: time.Now, local: map[string]stagedContext{}}
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (c *contextTransfers) create(ctx context.Context, runID, path string) (contextTransfer, error) {
	sum, err := fileSHA256(path)
	if err != nil {
		return contextTransfer{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return contextTransfer{}, fmt.Errorf("reading the staged context: %w", err)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return contextTransfer{}, fmt.Errorf("minting a context transfer token: %w", err)
	}
	now := c.now()
	tr := contextTransfer{id: xid.New().String(), token: hex.EncodeToString(raw), runID: runID, nodeID: c.nodeID}
	if _, err := c.db.ExecContext(ctx, `DELETE FROM build_context_transfers WHERE expires_at <= ?`, now.UnixMilli()); err != nil {
		return contextTransfer{}, fmt.Errorf("pruning expired context transfers: %w", err)
	}
	stamp := now.UTC().Format(time.RFC3339)
	if _, err := c.db.ExecContext(ctx, `INSERT INTO build_context_transfers (id, token_hash, run_id, node_id, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, tr.id, tokenHash(tr.token), runID, c.nodeID, now.Add(contextTransferTTL).UnixMilli(), stamp, stamp); err != nil {
		return contextTransfer{}, fmt.Errorf("recording a context transfer: %w", err)
	}
	c.mu.Lock()
	c.local[tr.id] = stagedContext{path: path, sha256: sum, size: info.Size()}
	c.mu.Unlock()
	return tr, nil
}

// consume spends the transfer id names when authHeader carries its own token, on whichever
// node runs it: one conditional UPDATE, so two nodes racing for one token cannot both win. It
// records the spending node, the only one the issuer will relay to, and marks a transfer this
// node issued as served already. ok is false for every refusal alike; err only for a database
// failure.
func (c *contextTransfers) consume(ctx context.Context, id, authHeader string) (contextTransfer, bool, error) {
	token, ok := strings.CutPrefix(strings.TrimSpace(authHeader), "Bearer ")
	if !ok || token == "" || !transferIDPattern.MatchString(id) {
		return contextTransfer{}, false, nil
	}
	now := c.now()
	res, err := c.db.ExecContext(ctx, `UPDATE build_context_transfers
		SET used_at = ?, consumed_by = ?, relayed_at = CASE WHEN node_id = ? THEN ? ELSE relayed_at END, updated_at = ?
		WHERE id = ? AND token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		now.UnixMilli(), c.nodeID, c.nodeID, now.UnixMilli(), now.UTC().Format(time.RFC3339), id, tokenHash(token), now.UnixMilli())
	if err != nil {
		return contextTransfer{}, false, fmt.Errorf("spending a context transfer: %w", err)
	}
	if coredb.RowsAffected(res) != 1 {
		return contextTransfer{}, false, nil
	}
	tr := contextTransfer{id: id}
	if err := c.db.QueryRowContext(ctx, `SELECT run_id, node_id FROM build_context_transfers WHERE id = ?`, id).Scan(&tr.runID, &tr.nodeID); err != nil {
		return contextTransfer{}, false, fmt.Errorf("reading a spent context transfer: %w", err)
	}
	return tr, true, nil
}

// claimRelay marks a transfer this node issued as served to from, once, and only when an agent
// spent its token on from itself, another node, inside the expiry window; from is the node
// the link's signature proved, never a value the request names.
func (c *contextTransfers) claimRelay(ctx context.Context, id, from string) (bool, error) {
	if !transferIDPattern.MatchString(id) || from == "" {
		return false, nil
	}
	now := c.now()
	res, err := c.db.ExecContext(ctx, `UPDATE build_context_transfers SET relayed_at = ?, updated_at = ?
		WHERE id = ? AND node_id = ? AND used_at IS NOT NULL AND relayed_at IS NULL AND expires_at > ?
		AND consumed_by = ? AND consumed_by <> node_id`,
		now.UnixMilli(), now.UTC().Format(time.RFC3339), id, c.nodeID, now.UnixMilli(), from)
	if err != nil {
		return false, fmt.Errorf("claiming a context relay: %w", err)
	}
	return coredb.RowsAffected(res) == 1, nil
}

func (c *contextTransfers) staged(id string) (stagedContext, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.local[id]
	return s, ok
}

// cancel forgets a transfer when its run ends, here and in the shared table.
func (c *contextTransfers) cancel(ctx context.Context, id string) error {
	c.mu.Lock()
	delete(c.local, id)
	c.mu.Unlock()
	if _, err := c.db.ExecContext(ctx, `DELETE FROM build_context_transfers WHERE id = ?`, id); err != nil {
		return fmt.Errorf("dropping a context transfer: %w", err)
	}
	return nil
}

// useCluster binds new transfers to nodeID and lets this node fetch contexts its peers
// issued through relay; set before Start, so no run mints a transfer without a node id.
func (s *Service) useCluster(nodeID string, relay ContextRelay) {
	s.transfers.nodeID = nodeID
	s.relay = relay
}

// OpenBuildContext serves a peer node the context this node issued, once, and only to the node
// an agent spent its token on; every other case is nodelink.ErrStreamNotFound.
func (s *Service) OpenBuildContext(ctx context.Context, from, transferID string) (nodelink.Stream, error) {
	staged, ok := s.transfers.staged(transferID)
	if !ok {
		return nodelink.Stream{}, nodelink.ErrStreamNotFound
	}
	claimed, err := s.transfers.claimRelay(ctx, transferID, from)
	if err != nil {
		return nodelink.Stream{}, err
	}
	if !claimed {
		return nodelink.Stream{}, nodelink.ErrStreamNotFound
	}
	f, err := os.Open(staged.path)
	if err != nil {
		return nodelink.Stream{}, fmt.Errorf("opening the staged context for node %s: %w", from, err)
	}
	return nodelink.Stream{Body: f, Size: staged.size, SHA256: staged.sha256}, nil
}

// contextSource is the service as the node link's stream source for contextHop.
type contextSource struct{ s *Service }

// OpenStream opens the context key names for the node from, through OpenBuildContext.
func (c contextSource) OpenStream(ctx context.Context, from, key string) (nodelink.Stream, error) {
	return c.s.OpenBuildContext(ctx, from, key)
}

// registerContextHop lets peers fetch the contexts this node issues; a nil link is the
// single-node case and registers nothing.
func registerContextHop(link *nodelink.Link, svc *Service) error {
	if link == nil {
		return nil
	}
	if err := link.RegisterStreamHop(contextHop, contextSource{s: svc}, contextHopRate); err != nil {
		return fmt.Errorf("builds: registering the build-context hop: %w", err)
	}
	return nil
}

// HandleAgentContext streams a run's staged context.tar to the agent that holds its one-shot
// token, from this node's disk or, when another node issued it, through that node. A wrong,
// reused or expired token is a 404, so the route is no oracle.
func (h *Handler) HandleAgentContext(w http.ResponseWriter, r *http.Request) {
	tr, ok, err := h.service.transfers.consume(r.Context(), chi.URLParam(r, "transferId"), r.Header.Get("Authorization"))
	if err != nil {
		h.app.Logger.Error("builds: spending a context transfer failed", "error", err)
		response.InternalErrorCode(w, r, ErrBuildContextUnavailable)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if tr.nodeID != h.service.transfers.nodeID {
		h.relayAgentContext(w, r, tr)
		return
	}
	staged, found := h.service.transfers.staged(tr.id)
	if !found {
		h.app.Logger.Warn("builds: a spent context transfer has no staged file on its issuing node", "run", tr.runID)
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(staged.path)
	if err != nil {
		h.app.Logger.Error("builds: opening a staged context failed", "run", tr.runID, "error", err)
		http.NotFound(w, r)
		return
	}
	defer func() { closeutil.Report(f.Close(), "staged context") }()
	writeAgentContext(h, w, tr.runID, f, staged.size)
}

// relayAgentContext streams a context another node issued, fetched from that node over the
// signed node link; the agent never learns the context was not on this node.
func (h *Handler) relayAgentContext(w http.ResponseWriter, r *http.Request, tr contextTransfer) {
	relay := h.service.relay
	if relay == nil {
		h.app.Logger.Error("builds: a context issued by another node cannot be relayed without the node link", "run", tr.runID, "node", tr.nodeID)
		response.ServiceUnavailableCode(w, r, ErrBuildContextNodeDown)
		return
	}
	body, size, err := relay.FetchStream(r.Context(), tr.nodeID, contextHop, tr.id)
	if errors.Is(err, nodelink.ErrStreamNotFound) {
		h.app.Logger.Warn("builds: the issuing node no longer has the context", "run", tr.runID, "node", tr.nodeID)
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.app.Logger.Error("builds: fetching a context from its issuing node failed", "run", tr.runID, "node", tr.nodeID, "error", err)
		response.ServiceUnavailableCode(w, r, ErrBuildContextNodeDown)
		return
	}
	defer func() { closeutil.Report(body.Close(), "relayed context") }()
	writeAgentContext(h, w, tr.runID, body, size)
}

func writeAgentContext(h *Handler, w http.ResponseWriter, runID string, body io.Reader, size int64) {
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if _, err := io.Copy(w, body); err != nil {
		h.app.Logger.Warn("builds: streaming a context to the agent failed", "run", runID, "error", err)
	}
}
