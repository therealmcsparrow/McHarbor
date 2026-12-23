// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// holdingRPC answers image fetches like an agent that holds the first download.
type holdingRPC struct {
	mu    sync.Mutex
	reply agentImagePayload
	err   error
	sent  []agentImagePayload
}

func (*holdingRPC) Available(context.Context, string) (bool, string) { return true, "" }

func (h *holdingRPC) Call(_ context.Context, _, _ string, payload []byte, _ func(string, []byte)) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var p agentImagePayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return nil, err
	}
	h.sent = append(h.sent, p)
	body, err := json.Marshal(h.reply)
	if err != nil {
		return nil, err
	}
	return body, h.err
}

func (*holdingRPC) Subscribe(func(envID, msgType string, frame []byte)) {}

func (h *holdingRPC) answer(reply agentImagePayload, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reply, h.err = reply, err
}

func (h *holdingRPC) last() agentImagePayload {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sent[len(h.sent)-1]
}

func waitForState(t *testing.T, s *Service, want string) ImageCache {
	t.Helper()
	var cache ImageCache
	for range 200 {
		caches, err := s.imageCaches(context.Background(), "env-1")
		if err != nil {
			t.Fatal(err)
		}
		if cache = caches["img-nixos"]; cache.State == want {
			return cache
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("cache is %+v, want state %s", cache, want)
	return cache
}

func holdService(t *testing.T) (*Service, *holdingRPC) {
	t.Helper()
	rpc := &holdingRPC{}
	s := registryService(t, rpc)
	base, ok := s.db.(registrySQLite)
	if !ok {
		t.Fatalf("db is %T", s.db)
	}
	s.db = holdDB{base}
	if _, err := s.db.Exec(context.Background(), `
		INSERT INTO plugin_addon_compute_images
			(id, kind, distro, release, arch, display_name, source_url, checksum_url, checksum_algo, is_builtin, created_at, updated_at)
		VALUES ('img-nixos', 'iso', 'nixos', '26.11', 'x86_64', 'NixOS', 'https://example.org/n.iso',
		        'https://example.org/n.iso.sha256', 'sha256', 1, '2026-12-23T00:00:00Z', '2026-12-23T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	return s, rpc
}

// TestAMismatchedImageWaitsForADecision pins the whole question: the download is held with
// both checksums, only the digest that was shown is accepted, and it never counts as verified.
func TestAMismatchedImageWaitsForADecision(t *testing.T) {
	ctx := context.Background()
	s, rpc := holdService(t)
	rpc.answer(agentImagePayload{HoldReason: "checksum_mismatch", Checksum: "actual", ExpectedChecksum: "published"}, errors.New("checksum mismatch"))
	if _, err := s.FetchImage(ctx, "img-nixos", ImageFetchRequest{EnvironmentID: "env-1"}); err != nil {
		t.Fatal(err)
	}
	held := waitForState(t, s, CacheStateHeld)
	if held.HoldReason != "checksum_mismatch" || held.ExpectedChecksum != "published" || held.ActualChecksum != "actual" {
		t.Fatalf("held row = %+v", held)
	}

	if _, err := s.FetchImage(ctx, "img-nixos", ImageFetchRequest{
		EnvironmentID: "env-1", AcknowledgeUnverified: true, AcceptChecksum: "something else",
	}); !errors.Is(err, ErrHeldChanged) {
		t.Fatalf("accepting other bytes: %v, want ErrHeldChanged", err)
	}

	rpc.answer(agentImagePayload{LocalPath: "/img/n.iso", SizeBytes: 9, Checksum: "actual", Verified: true}, nil)
	if _, err := s.FetchImage(ctx, "img-nixos", ImageFetchRequest{
		EnvironmentID: "env-1", AcknowledgeUnverified: true, AcceptChecksum: "actual",
	}); err != nil {
		t.Fatal(err)
	}
	ready := waitForState(t, s, CacheStateReady)
	if ready.Verified || ready.HoldReason != "" || ready.ActualChecksum != "" {
		t.Errorf("accepted row = %+v, want unverified and no longer held", ready)
	}
	if sent := rpc.last(); !sent.AllowUnverified || sent.Checksum != "actual" {
		t.Errorf("the host was sent %+v", sent)
	}
}

// TestAStrayAcknowledgementWaivesNothing: acknowledging an image that is not held must not
// switch its check off.
func TestAStrayAcknowledgementWaivesNothing(t *testing.T) {
	s, rpc := holdService(t)
	rpc.answer(agentImagePayload{LocalPath: "/img/n.iso", Verified: true}, nil)
	if _, err := s.FetchImage(context.Background(), "img-nixos", ImageFetchRequest{EnvironmentID: "env-1", AcknowledgeUnverified: true}); err != nil {
		t.Fatal(err)
	}
	if ready := waitForState(t, s, CacheStateReady); !ready.Verified {
		t.Error("a checked image lost its verified mark")
	}
	if rpc.last().AllowUnverified {
		t.Error("the host was told to skip the check")
	}
}

// emptyKV answers every lookup with "not set".
type emptyKV struct{ plugin.KVStore }

func (emptyKV) Get(context.Context, string) (string, bool, error) { return "", false, nil }

type holdDB struct{ registrySQLite }

func (holdDB) KV() plugin.KVStore { return emptyKV{} }
