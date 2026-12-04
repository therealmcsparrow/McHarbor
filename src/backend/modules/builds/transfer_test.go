// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// newPeerService is a second node's Service over the same database as the first.
func newPeerService(t *testing.T, database *sql.DB, nodeID string) *Service {
	t.Helper()
	svc := NewService(NewStore(database), nil, nil, nil, nil, t.TempDir(), nil)
	svc.useCluster(nodeID, nil)
	return svc
}

// spend consumes a transfer and fails the test on a database error, so a refusal is ok == false.
func spend(t *testing.T, c *contextTransfers, id, header string) bool {
	t.Helper()
	_, ok, err := c.consume(context.Background(), id, header)
	if err != nil {
		t.Fatalf("consume: %v", err)
	}
	return ok
}

func stagedTar(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "context.tar")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestContextTransferIsOneShotAndBoundToItsID(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	a, err := svc.transfers.create(ctx, "run-a", stagedTar(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.transfers.create(ctx, "run-b", stagedTar(t, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if spend(t, svc.transfers, a.id, "Bearer "+b.token) {
		t.Fatal("run b's token must not open run a's context")
	}
	if spend(t, svc.transfers, a.id, a.token) {
		t.Fatal("a token without the Bearer scheme must be refused")
	}
	got, ok, err := svc.transfers.consume(ctx, a.id, "Bearer "+a.token)
	if err != nil || !ok || got.runID != "run-a" {
		t.Fatalf("first use = %+v, %v, %v", got, ok, err)
	}
	if spend(t, svc.transfers, a.id, "Bearer "+a.token) {
		t.Fatal("a token must work once")
	}
}

// TestContextTransferIsSingleUseAcrossNodes: two nodes share one database, so a token the
// agent spent on one node is spent on the other too, whichever node issued it.
func TestContextTransferIsSingleUseAcrossNodes(t *testing.T) {
	issuer, database := newTestService(t)
	issuer.useCluster("node-a", nil)
	other := newPeerService(t, database, "node-b")
	ctx := context.Background()
	tr, err := issuer.transfers.create(ctx, "run-a", stagedTar(t, "bytes"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := other.transfers.consume(ctx, tr.id, "Bearer "+tr.token)
	if err != nil || !ok || got.nodeID != "node-a" || got.runID != "run-a" {
		t.Fatalf("first use on node b = %+v, %v, %v", got, ok, err)
	}
	if spend(t, issuer.transfers, tr.id, "Bearer "+tr.token) {
		t.Fatal("a token spent on node b must be spent on node a too")
	}
	if spend(t, other.transfers, tr.id, "Bearer "+tr.token) {
		t.Fatal("a token must work once on node b")
	}
}

func TestContextTransferExpiredIsRefused(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	clock := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	svc.transfers.now = func() time.Time { return clock }
	tr, err := svc.transfers.create(ctx, "run-a", stagedTar(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(contextTransferTTL + time.Second)
	if spend(t, svc.transfers, tr.id, "Bearer "+tr.token) {
		t.Fatal("an expired token must be refused")
	}
}

func TestContextTransferStoresOnlyTheTokenHash(t *testing.T) {
	svc, database := newTestService(t)
	tr, err := svc.transfers.create(context.Background(), "run-a", stagedTar(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := database.QueryRow(`SELECT token_hash FROM build_context_transfers WHERE id = ?`, tr.id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || strings.Contains(stored, tr.token) {
		t.Fatalf("the token must be stored hashed, got %q", stored)
	}
}

// agentGet asks h for a transfer the way an agent does.
func agentGet(h *Handler, id, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, contextTransferPath+id, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("transferId", id)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	h.HandleAgentContext(rec, req)
	return rec
}

func TestHandleAgentContextServesOnceThen404(t *testing.T) {
	svc, _ := newTestService(t)
	h := NewHandler(&router.AppDeps{Logger: slog.Default()}, svc)
	tr, err := svc.transfers.create(context.Background(), "run-a", stagedTar(t, "tar-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if rec := agentGet(h, tr.id, "wrong"); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	if rec := agentGet(h, tr.id, tr.token); rec.Code != http.StatusOK || rec.Body.String() != "tar-bytes" {
		t.Fatalf("first fetch: %d %q", rec.Code, rec.Body.String())
	}
	if rec := agentGet(h, tr.id, tr.token); rec.Code != http.StatusNotFound {
		t.Fatalf("second fetch: %d", rec.Code)
	}
}

type noLocalAgents struct{}

func (noLocalAgents) Transport(string) *coreagent.AgentTransport { return nil }
func (noLocalAgents) List() []coreagent.AgentConnection          { return nil }

// clusterNode is one node of a two-node test cluster: its Service, handler, link and the
// server other nodes reach it on.
type clusterNode struct {
	svc  *Service
	h    *Handler
	link *nodelink.Link
	srv  *httptest.Server
}

// twoNodeCluster builds nodes a and b over one database, each serving the node-to-node
// build-context hop, each listing both as live.
func twoNodeCluster(t *testing.T) (a, b *clusterNode) {
	t.Helper()
	first, database := newTestService(t)
	nodes := map[string]*clusterNode{}
	for _, id := range []string{"node-a", "node-b"} {
		n := &clusterNode{srv: httptest.NewServer(nil)}
		t.Cleanup(n.srv.Close)
		n.svc = first
		if id != "node-a" {
			n.svc = NewService(NewStore(database), nil, nil, nil, nil, t.TempDir(), nil)
		}
		n.link = nodelink.New(nodelink.NewOwners(database, id, n.srv.URL), nodelink.NewSigner("shared-secret"), noLocalAgents{},
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		n.link.SetRequireTLS(false) // an httptest peer is plain http; production requires TLS
		n.svc.useCluster(id, n.link)
		if err := registerContextHop(n.link, n.svc); err != nil {
			t.Fatal(err)
		}
		n.h = NewHandler(&router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, n.svc)
		r := chi.NewRouter()
		r.Get("/api/internal/node/stream/{hop}/{key}", func(w http.ResponseWriter, r *http.Request) {
			n.link.ServeStream(w, r, chi.URLParam(r, "hop"), chi.URLParam(r, "key"))
		})
		n.srv.Config.Handler = r
		nodes[id] = n
	}
	peers := func(context.Context) ([]nodelink.Peer, error) {
		return []nodelink.Peer{{NodeID: "node-a", AdvertiseURL: nodes["node-a"].srv.URL}, {NodeID: "node-b", AdvertiseURL: nodes["node-b"].srv.URL}}, nil
	}
	for _, n := range nodes {
		n.link.SetPeers(peers)
	}
	return nodes["node-a"], nodes["node-b"]
}

// TestHandleAgentContextRelaysFromTheIssuingNode: the agent reaches node b, which never had
// the context on disk; node b fetches it from node a over the signed hop and streams it.
func TestHandleAgentContextRelaysFromTheIssuingNode(t *testing.T) {
	a, b := twoNodeCluster(t)
	tr, err := a.svc.transfers.create(context.Background(), "run-a", stagedTar(t, "context-on-node-a"))
	if err != nil {
		t.Fatal(err)
	}
	rec := agentGet(b.h, tr.id, tr.token)
	if rec.Code != http.StatusOK || rec.Body.String() != "context-on-node-a" {
		t.Fatalf("relayed fetch: %d %q", rec.Code, rec.Body.String())
	}
	if rec := agentGet(a.h, tr.id, tr.token); rec.Code != http.StatusNotFound {
		t.Fatalf("a relayed token must be spent on the issuing node too: %d", rec.Code)
	}
	if _, err := a.svc.OpenBuildContext(context.Background(), "node-b", tr.id); err == nil {
		t.Fatal("the issuing node must serve a relayed context once")
	}
}

// TestHandleAgentContextIssuingNodeDown: when the issuing node cannot be reached the agent
// gets a 503 carrying the module's code, not a bare 404 that reads as a bad token.
func TestHandleAgentContextIssuingNodeDown(t *testing.T) {
	a, b := twoNodeCluster(t)
	tr, err := a.svc.transfers.create(context.Background(), "run-a", stagedTar(t, "x"))
	if err != nil {
		t.Fatal(err)
	}
	a.srv.Close()
	rec := agentGet(b.h, tr.id, tr.token)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("issuing node down: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Success || env.Code != string(ErrBuildContextNodeDown) {
		t.Fatalf("envelope = %+v (%v) %s", env, err, rec.Body.String())
	}
}

// TestOpenBuildContextRefusesAnUnspentOrForeignTransfer: the issuing side of the hop serves
// only a transfer the agent already spent, and only when it is the node that issued it.
func TestOpenBuildContextRefusesAnUnspentOrForeignTransfer(t *testing.T) {
	a, b := twoNodeCluster(t)
	ctx := context.Background()
	tr, err := a.svc.transfers.create(ctx, "run-a", stagedTar(t, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.OpenBuildContext(ctx, "node-b", tr.id); err == nil {
		t.Fatal("a transfer no agent has spent must not be served to a peer")
	}
	if _, ok, err := b.svc.transfers.consume(ctx, tr.id, "Bearer "+tr.token); err != nil || !ok {
		t.Fatalf("consume: %v %v", ok, err)
	}
	if _, err := b.svc.OpenBuildContext(ctx, "node-a", tr.id); err == nil {
		t.Fatal("a node that did not issue the transfer must not serve it")
	}
	bc, err := a.svc.OpenBuildContext(ctx, "node-b", tr.id)
	if err != nil {
		t.Fatalf("issuing node: %v", err)
	}
	closeTestBody(t, bc.Body)
}

func closeTestBody(t *testing.T, c io.Closer) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestContextSpentLocallyIsNeverRelayed: a token the agent spent on the issuing node itself
// was served there, so no peer may fetch the same context afterwards (review proof 1).
func TestContextSpentLocallyIsNeverRelayed(t *testing.T) {
	a, _ := twoNodeCluster(t)
	ctx := context.Background()
	tr, err := a.svc.transfers.create(ctx, "run-a", stagedTar(t, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := a.svc.transfers.consume(ctx, tr.id, "Bearer "+tr.token); err != nil || !ok {
		t.Fatalf("local consume: %v %v", ok, err)
	}
	if bc, err := a.svc.OpenBuildContext(ctx, "node-b", tr.id); err == nil {
		closeTestBody(t, bc.Body)
		t.Fatal("a context spent on its issuing node was served again to node-b")
	}
	if bc, err := a.svc.OpenBuildContext(ctx, "node-a", tr.id); err == nil {
		closeTestBody(t, bc.Body)
		t.Fatal("a context must never be relayed to the node that issued it")
	}
}

// TestContextRelayedOnlyToTheSpendingNode: the issuer serves a relayed context only to the node
// the agent spent the token on, never to another live node asking first (review proof 2).
func TestContextRelayedOnlyToTheSpendingNode(t *testing.T) {
	a, b := twoNodeCluster(t)
	ctx := context.Background()
	tr, err := a.svc.transfers.create(ctx, "run-a", stagedTar(t, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := b.svc.transfers.consume(ctx, tr.id, "Bearer "+tr.token); err != nil || !ok {
		t.Fatalf("consume: %v %v", ok, err)
	}
	if bc, err := a.svc.OpenBuildContext(ctx, "node-c-not-the-spender", tr.id); err == nil {
		closeTestBody(t, bc.Body)
		t.Fatal("served to a node other than the one that spent the token")
	}
	bc, err := a.svc.OpenBuildContext(ctx, "node-b", tr.id)
	if err != nil {
		t.Fatalf("the spending node must still get it after a refused stranger: %v", err)
	}
	closeTestBody(t, bc.Body)
}

// TestConsumeRecordsTheSpendingNode: the row names who spent it, and a local spend is
// recorded as served in the same statement.
func TestConsumeRecordsTheSpendingNode(t *testing.T) {
	a, b := twoNodeCluster(t)
	ctx := context.Background()
	local, err := a.svc.transfers.create(ctx, "run-a", stagedTar(t, "x"))
	if err != nil {
		t.Fatal(err)
	}
	remote, err := a.svc.transfers.create(ctx, "run-b", stagedTar(t, "y"))
	if err != nil {
		t.Fatal(err)
	}
	if !spend(t, a.svc.transfers, local.id, "Bearer "+local.token) || !spend(t, b.svc.transfers, remote.id, "Bearer "+remote.token) {
		t.Fatal("consume")
	}
	read := func(id string) (string, bool) {
		var by string
		var relayed sql.NullInt64
		if err := a.svc.store.db.QueryRow(`SELECT consumed_by, relayed_at FROM build_context_transfers WHERE id = ?`, id).Scan(&by, &relayed); err != nil {
			t.Fatal(err)
		}
		return by, relayed.Valid
	}
	if by, relayed := read(local.id); by != "node-a" || !relayed {
		t.Fatalf("local spend: consumed_by=%q relayed=%v", by, relayed)
	}
	if by, relayed := read(remote.id); by != "node-b" || relayed {
		t.Fatalf("remote spend: consumed_by=%q relayed=%v", by, relayed)
	}
}

// TestContextHopRegistersOnce: the module's registration is refused a second time with the
// link's named error, and a node without a link registers nothing.
func TestContextHopRegistersOnce(t *testing.T) {
	a, _ := twoNodeCluster(t)
	if err := registerContextHop(a.link, a.svc); !errors.Is(err, nodelink.ErrStreamHopRegistered) {
		t.Fatalf("second registration: %v", err)
	}
	if err := registerContextHop(nil, a.svc); err != nil {
		t.Fatalf("no link: %v", err)
	}
}
