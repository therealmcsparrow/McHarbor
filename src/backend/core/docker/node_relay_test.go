// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
)

type fakeRelay struct{}

func (fakeRelay) Transport(string) http.RoundTripper { return http.DefaultTransport }

func (fakeRelay) RemoteNode(context.Context, string) (string, bool) { return "node-b", true }

// TestPoolOptionsInstallTheNodeRelay covers the port that replaced the core/nodelink import:
// no option leaves the pool local, a nil option is skipped, and WithNodeRelay installs it.
func TestPoolOptionsInstallTheNodeRelay(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if p := NewClientPool(nil, nil, logger); p.nodeLink != nil {
		t.Fatal("a pool built without a relay has one")
	}
	if p := NewClientPool(nil, nil, logger, nil); p.nodeLink != nil {
		t.Fatal("a nil option installed a relay")
	}
	p := NewClientPool(nil, nil, logger, nil, WithNodeRelay(fakeRelay{}))
	if _, ok := p.nodeLink.(fakeRelay); !ok {
		t.Fatalf("WithNodeRelay did not install the relay: %T", p.nodeLink)
	}
	if node, ok := p.nodeLink.RemoteNode(context.Background(), "env"); !ok || node != "node-b" {
		t.Fatalf("relay answered (%q, %v)", node, ok)
	}
}
