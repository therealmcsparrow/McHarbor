// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/xid"
)

const testHop = "test-objects"

// objectStore is a fake serving module: key to bytes, each served once.
type objectStore struct {
	mu      sync.Mutex
	entries map[string][]byte
	asked   []string
}

func (s *objectStore) put(key, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = []byte(body)
}

func (s *objectStore) OpenStream(_ context.Context, from, key string) (Stream, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, from)
	body, ok := s.entries[key]
	if !ok {
		return Stream{}, ErrStreamNotFound
	}
	delete(s.entries, key)
	sum := sha256.Sum256(body)
	return Stream{Body: io.NopCloser(bytes.NewReader(body)), Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}, nil
}

type streamNode struct {
	link  *Link
	srv   *httptest.Server
	store *objectStore
}

// streamCluster starts one node per id, each serving the generic route; register false leaves
// the hop unregistered, so the route has nothing to serve.
func streamCluster(t *testing.T, register bool, ids ...string) map[string]*streamNode {
	t.Helper()
	nodes := map[string]*streamNode{}
	for _, id := range ids {
		n := &streamNode{srv: httptest.NewServer(nil), store: &objectStore{entries: map[string][]byte{}}}
		t.Cleanup(n.srv.Close)
		n.link = New(NewOwners(migrated(t), id, n.srv.URL), NewSigner("shared-secret"), noAgents{}, quiet())
		n.link.SetRequireTLS(false) // an httptest peer is plain http; production requires TLS
		if register {
			if err := n.link.RegisterStreamHop(testHop, n.store, 100); err != nil {
				t.Fatal(err)
			}
		}
		n.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hop, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, streamRoute), "/")
			n.link.ServeStream(w, r, hop, key)
		})
		nodes[id] = n
	}
	peers := func(context.Context) ([]Peer, error) {
		out := []Peer{}
		for _, id := range ids {
			out = append(out, Peer{NodeID: id, AdvertiseURL: nodes[id].srv.URL})
		}
		return out, nil
	}
	for _, n := range nodes {
		n.link.SetPeers(peers)
	}
	return nodes
}

func streamClaims(from, to, hop, key string) Claims {
	return Claims{Hop: hop, NodeID: from, Audience: to, Method: http.MethodGet, Path: streamClaimPrefix + hop + "/" + key}
}

func signedStreamGet(t *testing.T, s *Signer, base, hop, key string, c Claims) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+streamRoute+hop+"/"+key, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustSign(t, s, req, c, xid.New().String(), emptyDigest())
	return req
}

// doStream sends req and returns its status and a bounded body, closing it.
func doStream(t *testing.T, req *http.Request) (int, []byte) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

func readAllClose(t *testing.T, body io.ReadCloser) ([]byte, error) {
	t.Helper()
	got, err := io.ReadAll(body)
	if cerr := body.Close(); cerr != nil {
		t.Fatal(cerr)
	}
	return got, err
}

func TestStreamFetchFromTheServingNode(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	nodes["node-a"].store.put("k1", "object-bytes")
	body, size, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "k1")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	got, err := readAllClose(t, body)
	if err != nil || string(got) != "object-bytes" || size != int64(len("object-bytes")) {
		t.Fatalf("fetched %q (%d), %v", got, size, err)
	}
	if asked := nodes["node-a"].store.asked; len(asked) != 1 || asked[0] != "node-b" {
		t.Fatalf("the source must be told the signed asking node, got %v", asked)
	}
}

func TestStreamFetchMissingIsNotFound(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	if _, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "nope"); !errors.Is(err, ErrStreamNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestStreamFetchFromADeadNodeIsNodeDown(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	nodes["node-a"].srv.Close()
	if _, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "k1"); !errors.Is(err, ErrStreamNodeDown) {
		t.Fatalf("err = %v", err)
	}
	if _, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-z", testHop, "k1"); !errors.Is(err, ErrStreamNodeDown) {
		t.Fatalf("a node that is not live: err = %v", err)
	}
}

// TestStreamFetchHeaderDeadline: a peer that accepts the connection but never answers is
// given up on at the header deadline, not held for the caller's whole context.
func TestStreamFetchHeaderDeadline(t *testing.T) {
	old := streamHeaderTimeout
	streamHeaderTimeout = 150 * time.Millisecond
	t.Cleanup(func() { streamHeaderTimeout = old })
	nodes := streamCluster(t, true, "node-a", "node-b")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	nodes["node-a"].srv.Config.Handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	})
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	start := time.Now()
	_, _, err := nodes["node-b"].link.FetchStream(ctx, "node-a", testHop, "k1")
	if !errors.Is(err, ErrStreamNodeDown) {
		t.Fatalf("a silent peer must be node-down, err = %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("the header deadline did not fire, took %s", took)
	}
}

// TestStreamFetchDeadlineLiftedAfterHeaders: once the reply head arrived, a body slower than
// the header deadline still streams whole.
func TestStreamFetchDeadlineLiftedAfterHeaders(t *testing.T) {
	old := streamHeaderTimeout
	streamHeaderTimeout = 150 * time.Millisecond
	t.Cleanup(func() { streamHeaderTimeout = old })
	nodes := streamCluster(t, true, "node-a", "node-b")
	a := nodes["node-a"]
	honest := a.srv.Config.Handler
	a.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		honest.ServeHTTP(&slowWriter{ResponseWriter: w, pause: 400 * time.Millisecond}, r)
	})
	a.store.put("k1", "slow-body")
	body, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "k1")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	got, err := readAllClose(t, body)
	if err != nil || string(got) != "slow-body" {
		t.Fatalf("a body slower than the header deadline must still arrive, got %q, %v", got, err)
	}
}

// slowWriter flushes the head at once, then waits before the body.
type slowWriter struct {
	http.ResponseWriter
	pause time.Duration
	done  bool
}

func (s *slowWriter) Write(p []byte) (int, error) {
	if !s.done {
		s.done = true
		s.WriteHeader(http.StatusOK)
		if f, ok := s.ResponseWriter.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(s.pause)
	}
	return s.ResponseWriter.Write(p)
}

func TestStreamServeRefusals(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	a, b := nodes["node-a"], nodes["node-b"]
	signer := b.link.signer
	cases := map[string]struct {
		req  func() *http.Request
		want int
	}{
		"unsigned": {func() *http.Request {
			req, err := http.NewRequest(http.MethodGet, a.srv.URL+streamRoute+testHop+"/k1", nil)
			if err != nil {
				t.Fatal(err)
			}
			return req
		}, http.StatusUnauthorized},
		"origin": {func() *http.Request {
			req := signedStreamGet(t, signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1"))
			req.Header.Set("Origin", "https://evil.example")
			return req
		}, http.StatusForbidden},
		"other secret": {func() *http.Request {
			return signedStreamGet(t, NewSigner("not-the-secret"), a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1"))
		}, http.StatusUnauthorized},
		"addressed to another node": {func() *http.Request {
			return signedStreamGet(t, signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-c", testHop, "k1"))
		}, http.StatusUnauthorized},
		"signed for another key": {func() *http.Request {
			return signedStreamGet(t, signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k2"))
		}, http.StatusUnauthorized},
		"signed for another hop": {func() *http.Request {
			return signedStreamGet(t, signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", "other-hop", "k1"))
		}, http.StatusUnauthorized},
		"a built-in hop's label": {func() *http.Request {
			c := streamClaims("node-b", "node-a", testHop, "k1")
			c.Hop = HopStats
			return signedStreamGet(t, signer, a.srv.URL, testHop, "k1", c)
		}, http.StatusUnauthorized},
		"not a live node": {func() *http.Request {
			return signedStreamGet(t, signer, a.srv.URL, testHop, "k1", streamClaims("node-x", "node-a", testHop, "k1"))
		}, http.StatusForbidden},
	}
	for name, tc := range cases {
		a.store.put("k1", "secret-object")
		status, body := doStream(t, tc.req())
		if status != tc.want || bytes.Contains(body, []byte("secret-object")) {
			t.Fatalf("%s: status %d, want %d (%s)", name, status, tc.want, body)
		}
	}
	if len(a.store.asked) != 0 {
		t.Fatalf("a refused request must never reach the source, asked %v", a.store.asked)
	}
}

func TestStreamServeRefusesAReplayedNonce(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	a := nodes["node-a"]
	a.store.put("k1", "x")
	req := signedStreamGet(t, nodes["node-b"].link.signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1"))
	replay := req.Clone(context.Background())
	if status, _ := doStream(t, req); status != http.StatusOK {
		t.Fatalf("first: %d", status)
	}
	a.store.put("k1", "x")
	if status, _ := doStream(t, replay); status != http.StatusUnauthorized {
		t.Fatalf("replay: %d", status)
	}
}

// TestStreamFetchRefusesATamperedBody: bytes that do not hash to the signed digest are never
// handed on whole; the final chunk is withheld and the read fails.
func TestStreamFetchRefusesATamperedBody(t *testing.T) {
	nodes := streamCluster(t, true, "node-a", "node-b")
	a := nodes["node-a"]
	honest := a.srv.Config.Handler
	a.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		honest.ServeHTTP(&flipWriter{ResponseWriter: w}, r)
	})
	a.store.put("k1", "abcdef")
	body, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "k1")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	got, err := io.ReadAll(body)
	closeQuietly(body)
	if err == nil || len(got) == 6 {
		t.Fatalf("a tampered body must fail the read, got %q, %v", got, err)
	}
}

// flipWriter flips the first body byte in flight, keeping headers and length intact.
type flipWriter struct {
	http.ResponseWriter
	done bool
}

func (f *flipWriter) Write(p []byte) (int, error) {
	if !f.done && len(p) > 0 {
		f.done = true
		q := append([]byte(nil), p...)
		q[0] ^= 0xff
		return f.ResponseWriter.Write(q)
	}
	return f.ResponseWriter.Write(p)
}

// TestStreamHopAbsence: with nothing registered a correctly signed read is a 404 and never
// reaches anything, and a nil link answers every call without panicking.
func TestStreamHopAbsence(t *testing.T) {
	nodes := streamCluster(t, false, "node-a", "node-b")
	a := nodes["node-a"]
	status, _ := doStream(t, signedStreamGet(t, nodes["node-b"].link.signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1")))
	if status != http.StatusNotFound {
		t.Fatalf("an unregistered hop must be 404, got %d", status)
	}
	if _, ok := a.link.StreamHopRate(testHop); ok {
		t.Fatal("an unregistered hop must report no rate")
	}
	if _, _, err := nodes["node-b"].link.FetchStream(context.Background(), "node-a", testHop, "k1"); !errors.Is(err, ErrStreamNotFound) {
		t.Fatalf("fetching an unregistered hop: %v", err)
	}
	var nilLink *Link
	if err := nilLink.RegisterStreamHop(testHop, &objectStore{}, 1); !errors.Is(err, ErrNoLink) {
		t.Fatalf("nil link register: %v", err)
	}
	if _, ok := nilLink.StreamHopRate(testHop); ok {
		t.Fatal("a nil link has no hops")
	}
	if _, _, err := nilLink.FetchStream(context.Background(), "node-a", testHop, "k1"); !errors.Is(err, ErrCannotForward) {
		t.Fatalf("nil link fetch: %v", err)
	}
	rec := httptest.NewRecorder()
	nilLink.ServeStream(rec, httptest.NewRequest(http.MethodGet, streamRoute+testHop+"/k1", nil), testHop, "k1")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil link serve: %d", rec.Code)
	}
}

// TestStreamHopRegistration: a hop registers once, a duplicate or invalid registration is a
// named error that leaves the first in place, and the rate is the registered one.
func TestStreamHopRegistration(t *testing.T) {
	l := New(NewOwners(nil, "node-a", ""), NewSigner("s"), noAgents{}, quiet())
	first := &objectStore{entries: map[string][]byte{}}
	if err := l.RegisterStreamHop(testHop, first, 42); err != nil {
		t.Fatal(err)
	}
	if err := l.RegisterStreamHop(testHop, &objectStore{}, 7); !errors.Is(err, ErrStreamHopRegistered) {
		t.Fatalf("duplicate: %v", err)
	}
	if rate, ok := l.StreamHopRate(testHop); !ok || rate != 42 {
		t.Fatalf("rate = %d, %v; the first registration must stand", rate, ok)
	}
	if h, _ := l.streamHop(testHop); h.src != first {
		t.Fatal("a refused duplicate replaced the first source")
	}
	for name, reg := range map[string]func() error{
		"reserved":  func() error { return l.RegisterStreamHop(HopAgentRPC, first, 1) },
		"malformed": func() error { return l.RegisterStreamHop("Bad/Hop", first, 1) },
		"no source": func() error { return l.RegisterStreamHop("other", nil, 1) },
		"no rate":   func() error { return l.RegisterStreamHop("other", first, 0) },
	} {
		if err := reg(); !errors.Is(err, ErrStreamHopInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// TestStreamServeOrdering: the browser and plaintext refusals come before verification, and an
// unregistered hop is only revealed to a verified caller; a hop registered after the route was
// already serving is served from then on.
func TestStreamServeOrdering(t *testing.T) {
	nodes := streamCluster(t, false, "node-a", "node-b")
	a, b := nodes["node-a"], nodes["node-b"]
	unsigned, err := http.NewRequest(http.MethodGet, a.srv.URL+streamRoute+testHop+"/k1", nil)
	if err != nil {
		t.Fatal(err)
	}
	unsigned.Header.Set("Origin", "https://evil.example")
	if status, _ := doStream(t, unsigned); status != http.StatusForbidden {
		t.Fatalf("an unsigned browser request must be refused as a browser first, got %d", status)
	}
	unsigned.Header.Del("Origin")
	if status, _ := doStream(t, unsigned); status != http.StatusUnauthorized {
		t.Fatalf("an unsigned read of an unregistered hop must be 401, not reveal the hop: %d", status)
	}
	a.link.SetRequireTLS(true)
	if status, _ := doStream(t, signedStreamGet(t, b.link.signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1"))); status == http.StatusOK || status == http.StatusNotFound {
		t.Fatalf("plain http must be refused before the hop is looked up, got %d", status)
	}
	a.link.SetRequireTLS(false)
	if err := a.link.RegisterStreamHop(testHop, a.store, 10); err != nil {
		t.Fatal(err)
	}
	a.store.put("k1", "late")
	status, body := doStream(t, signedStreamGet(t, b.link.signer, a.srv.URL, testHop, "k1", streamClaims("node-b", "node-a", testHop, "k1")))
	if status != http.StatusOK || string(body) != "late" {
		t.Fatalf("a hop registered while serving: %d %q", status, body)
	}
}
