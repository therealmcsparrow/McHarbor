// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type fakeReloader struct{ calls int }

func (f *fakeReloader) Reload() (string, error) { f.calls++; return "fp-from-reloader", nil }
func (f *fakeReloader) CertPath() string        { return "" }

// TestRegenerateUsesTheReloaderPublishedAfterMount pins the boot order main.go has:
// the holder is handed to settings empty and filled after every Mount.
func TestRegenerateUsesTheReloaderPublishedAfterMount(t *testing.T) {
	holder := tlsreload.NewHolder()
	h := NewHandler(&router.AppDeps{Config: &config.Config{DataDir: t.TempDir()}}, holder)

	reloader := &fakeReloader{}
	holder.Store(reloader)

	fp, err := h.service.RegenerateSelfSigned(context.Background())
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	if reloader.calls != 1 || fp != "fp-from-reloader" {
		t.Fatalf("regeneration answered %q after %d reload(s); want the late reloader's fingerprint after 1", fp, reloader.calls)
	}
}

// TestRegenerateWithoutAReloaderReadsTheDisk covers plain HTTP: an empty holder, and no holder at all.
func TestRegenerateWithoutAReloaderReadsTheDisk(t *testing.T) {
	for _, holder := range []*tlsreload.Holder{tlsreload.NewHolder(), nil} {
		h := NewHandler(&router.AppDeps{Config: &config.Config{DataDir: t.TempDir()}}, holder)
		fp, err := h.service.RegenerateSelfSigned(context.Background())
		if err != nil {
			t.Fatalf("regenerate: %v", err)
		}
		if fp == "" || fp == "fp-from-reloader" {
			t.Fatalf("want the on-disk fingerprint, got %q", fp)
		}
	}
}
