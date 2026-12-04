// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package nodelink

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/rs/xid"
)

// replayOf rebuilds req with the same signed headers and the given body, as an attacker who
// captured one cluster event on the wire would.
func replayOf(t *testing.T, req *http.Request, body []byte) *http.Request {
	t.Helper()
	again, err := http.NewRequest(req.Method, req.URL.String(), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	again.Header = req.Header.Clone()
	return again
}

// TestClusterEventSpendsTheNonceAndChecksTheBody: a captured event replayed verbatim, or
// re-sent with another body under the same signature, never reaches the receiver again.
func TestClusterEventSpendsTheNonceAndChecksTheBody(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	url := nodes["node-a"].srv.URL
	body := []byte(`{"v":1,"id":"e1"}`)
	first := signedEvent(t, NewSigner("shared-secret"), url, eventClaims("node-b", "node-a"), body)
	replay := replayOf(t, first, body)
	if code := statusOf(t, first); code != http.StatusNoContent {
		t.Fatalf("first delivery: status = %d, want 204", code)
	}
	if code := statusOf(t, replay); code != http.StatusUnauthorized {
		t.Fatalf("replayed nonce: status = %d, want 401", code)
	}

	signed := signedEvent(t, NewSigner("shared-secret"), url, eventClaims("node-b", "node-a"), body)
	tampered := replayOf(t, signed, []byte(`{"v":1,"id":"e2"}`))
	if code := statusOf(t, tampered); code != http.StatusUnauthorized {
		t.Fatalf("tampered body: status = %d, want 401", code)
	}
	if n := nodes["node-a"].sink.count(); n != 1 {
		t.Fatalf("receiver got %d events, want only the first", n)
	}
}

// TestClusterEventRefusesAnotherMethodPathOrAStreamedDigest: a valid signature for the hop
// is still refused unless it signs POST to the cluster-event path over a hashed body, so a
// signature minted for another call shape cannot be replayed here.
func TestClusterEventRefusesAnotherMethodPathOrAStreamedDigest(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	url := nodes["node-a"].srv.URL
	body := []byte(`{}`)
	s := NewSigner("shared-secret")

	get := eventClaims("node-b", "node-a")
	get.Method = http.MethodGet
	path := eventClaims("node-b", "node-a")
	path.Path = "/stream"
	streamed, err := http.NewRequest(http.MethodPost, url+clusterEventRoute, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	mustSign(t, s, streamed, eventClaims("node-b", "node-a"), xid.New().String(), streamDigest)

	for name, req := range map[string]*http.Request{
		"signed as GET":         signedEvent(t, s, url, get, body),
		"signed for other path": signedEvent(t, s, url, path, body),
		"streamed digest":       streamed,
	} {
		if code := statusOf(t, req); code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", name, code)
		}
	}
	if n := nodes["node-a"].sink.count(); n != 0 {
		t.Fatalf("%d refused requests reached the receiver", n)
	}
}

// TestClusterEventRequiresADeclaredLength: a chunked body declares no length and is refused
// before a byte is read, even when it is small and correctly signed.
func TestClusterEventRequiresADeclaredLength(t *testing.T) {
	nodes := eventCluster(t, "node-a", "node-b")
	body := []byte(`{}`)
	req := signedEvent(t, NewSigner("shared-secret"), nodes["node-a"].srv.URL, eventClaims("node-b", "node-a"), body)
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = -1
	req.GetBody = nil
	if code := statusOf(t, req); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked event: status = %d, want 413", code)
	}
	if n := nodes["node-a"].sink.count(); n != 0 {
		t.Fatalf("an undeclared length reached the receiver %d times", n)
	}
}
