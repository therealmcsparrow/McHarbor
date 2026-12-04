// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package tlsreload_test

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
)

type fakeReloader struct{ path string }

func (f fakeReloader) Reload() (string, error) { return "fp", nil }
func (f fakeReloader) CertPath() string        { return f.path }

// TestHolderAbsenceIsNilSafe guards plain-HTTP boots: no reloader, and even no
// holder, must read as "none" rather than panic in a request handler.
func TestHolderAbsenceIsNilSafe(t *testing.T) {
	var nilHolder *tlsreload.Holder
	nilHolder.Store(fakeReloader{})
	if got := nilHolder.Current(); got != nil {
		t.Fatalf("nil holder Current() = %v, want nil", got)
	}
	if got := tlsreload.NewHolder().Current(); got != nil {
		t.Fatalf("empty holder Current() = %v, want nil", got)
	}
}

// TestHolderPublishesTheReloaderBuiltAfterMount is the reason the holder
// exists: a module given it at mount time sees the reloader stored later.
func TestHolderPublishesTheReloaderBuiltAfterMount(t *testing.T) {
	h := tlsreload.NewHolder()
	readAtMount := h
	h.Store(fakeReloader{path: "/data/tls/cert.pem"})
	got := readAtMount.Current()
	if got == nil || got.CertPath() != "/data/tls/cert.pem" {
		t.Fatalf("Current() after Store = %v, want the stored reloader", got)
	}
}
