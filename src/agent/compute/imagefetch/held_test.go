// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package imagefetch

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFindChecksumReadsEveryPublishedShape(t *testing.T) {
	d256, other := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	d512 := strings.Repeat("ef", 64)
	for name, tc := range map[string]struct {
		body, file, algo string
		dedicated        bool
		want             string
	}{
		"sums file":            {other + " *b.iso\n" + d256 + " *a.iso\n", "a.iso", "sha256", false, d256},
		"bsd, fedora":          {"# a.qcow2: 12 bytes\nSHA256 (b.qcow2) = " + other + "\nSHA256 (a.qcow2) = " + d256 + "\n", "a.qcow2", "sha256", false, d256},
		"bare digest, alpine":  {d512 + "\n", "a.qcow2", "sha512", true, d512},
		"other name, nixos":    {d256 + "  nixos-minimal-26.11.iso", "latest-nixos-minimal.iso", "sha256", true, d256},
		"other name, shared":   {d256 + "  something-else.iso", "a.iso", "sha256", false, ""},
		"two digests, own":     {d256 + "  x.iso\n" + other + "  y.iso", "a.iso", "sha256", true, ""},
		"wrong length":         {d256 + "  a.iso", "a.iso", "sha512", true, ""},
		"error page, not hash": {"<html> a.iso", "a.iso", "sha256", true, ""},
	} {
		got, err := findChecksum(tc.body, tc.file, tc.algo, tc.dedicated)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, tc.want)
		}
	}
}

func TestRealFedoraChecksumFileIsRead(t *testing.T) {
	text, err := bundledRing(t).VerifyClearsigned(fixture(t, "fedora-45-CHECKSUM"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := findChecksum(string(text), "Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2", "sha256", false)
	if err != nil || got != "50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0" {
		t.Fatalf("got %q, %v", got, err)
	}
}

type mirror struct {
	url       string
	downloads atomic.Int64
	fetcher   *Fetcher
}

// newMirror serves one image and a checksum file with the given body, or a 404 for "".
func newMirror(t *testing.T, image []byte, sums string) *mirror {
	t.Helper()
	m := &mirror{}
	mux := http.NewServeMux()
	mux.HandleFunc("/disk.qcow2", func(w http.ResponseWriter, _ *http.Request) {
		m.downloads.Add(1)
		if _, err := w.Write(image); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("/SHA256SUMS", func(w http.ResponseWriter, r *http.Request) {
		if sums == "" {
			http.NotFound(w, r)
			return
		}
		if _, err := w.Write([]byte(sums)); err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	f, err := New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	f.client = srv.Client()
	m.url, m.fetcher = srv.URL, f
	return m
}

func (m *mirror) request() Request {
	return Request{ImageID: "img-1", Kind: KindCloudImage, SourceURL: m.url + "/disk.qcow2", ChecksumURL: m.url + "/SHA256SUMS"}
}

func (m *mirror) list(t *testing.T) []Cached {
	t.Helper()
	cached, err := m.fetcher.List(nil)
	if err != nil {
		t.Fatal(err)
	}
	return cached
}

func TestAMismatchIsHeldAndKeptOnlyOnTheOperatorsWord(t *testing.T) {
	image := []byte("not what was published")
	actual := fmt.Sprintf("%x", sha256.Sum256(image))
	published := strings.Repeat("ab", 32)
	m := newMirror(t, image, published+"  disk.qcow2\n")

	_, err := m.fetcher.Fetch(context.Background(), m.request(), nil)
	var held *HeldError
	if !errors.As(err, &held) || held.Reason != HoldChecksumMismatch || held.Expected != published || held.Actual != actual {
		t.Fatalf("got %v, want a held mismatch", err)
	}
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Error("the hold hides that this was a mismatch")
	}
	if got := m.list(t); len(got) != 0 {
		t.Fatalf("a held image is listed as usable: %+v", got)
	}

	accept := m.request()
	accept.AllowUnverified, accept.Checksum = true, actual
	res, err := m.fetcher.Fetch(context.Background(), accept, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Verified {
		t.Error("an accepted mismatch is reported as verified")
	}
	if n := m.downloads.Load(); n != 1 {
		t.Errorf("downloaded %d times, want the held copy to be used", n)
	}
	if got := m.list(t); len(got) != 1 || got[0].Verified {
		t.Errorf("listed as %+v, want one unverified image", got)
	}
	if err := m.fetcher.Remove("img-1", nil); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(m.fetcher.Root()); err != nil || len(left) != 0 {
		t.Errorf("removing left %v behind (%v)", left, err)
	}
}

func TestAcceptingOtherBytesDoesNotReleaseTheHeldImage(t *testing.T) {
	m := newMirror(t, []byte("tampered"), strings.Repeat("ab", 32)+"  disk.qcow2\n")
	if _, err := m.fetcher.Fetch(context.Background(), m.request(), nil); err == nil {
		t.Fatal("a mismatch installed")
	}
	accept := m.request()
	accept.AllowUnverified, accept.Checksum = true, strings.Repeat("cd", 32)
	var held *HeldError
	if _, err := m.fetcher.Fetch(context.Background(), accept, nil); !errors.As(err, &held) {
		t.Fatalf("got %v, want it held again", err)
	}
	if got := m.list(t); len(got) != 0 {
		t.Fatalf("installed %+v", got)
	}
}

func TestAnUnreadableChecksumAsksBeforeDownloading(t *testing.T) {
	for name, sums := range map[string]string{"gone": "", "not listed": strings.Repeat("ab", 32) + "  other.qcow2\n"} {
		m := newMirror(t, []byte("image"), sums)
		_, err := m.fetcher.Fetch(context.Background(), m.request(), nil)
		var held *HeldError
		if !errors.As(err, &held) || held.Reason != HoldChecksumMissing {
			t.Fatalf("%s: got %v, want a held image", name, err)
		}
		if m.downloads.Load() != 0 {
			t.Errorf("%s: downloaded before asking", name)
		}
		accept := m.request()
		accept.AllowUnverified = true
		if res, err := m.fetcher.Fetch(context.Background(), accept, nil); err != nil || res.Verified {
			t.Errorf("%s: accepted fetch = %+v, %v", name, res, err)
		}
	}
}

func TestAWaiverNeverSuppressesAPublishedMismatch(t *testing.T) {
	m := newMirror(t, []byte("tampered"), strings.Repeat("ab", 32)+"  disk.qcow2\n")
	waived := m.request()
	waived.AllowUnverified = true
	var held *HeldError
	if _, err := m.fetcher.Fetch(context.Background(), waived, nil); !errors.As(err, &held) || held.Reason != HoldChecksumMismatch {
		t.Fatalf("got %v, want the mismatch held", err)
	}
}

func TestAFailedSignatureIsRefusedEvenWithAWaiver(t *testing.T) {
	m := newMirror(t, []byte("image"), strings.Repeat("ab", 32)+"  disk.qcow2\n")
	m.fetcher.keyring = bundledRing(t)
	req := m.request()
	req.SignatureURL, req.AllowUnverified = req.ChecksumURL, true
	var held *HeldError
	if _, err := m.fetcher.Fetch(context.Background(), req, nil); !errors.Is(err, ErrSignature) || errors.As(err, &held) {
		t.Fatalf("got %v, want a refused signature", err)
	}
}
