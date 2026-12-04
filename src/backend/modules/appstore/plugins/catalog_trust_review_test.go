// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

const trustTestDownload = trustTestCatalog + "/files/addon-trusttest-2026.12.01.tar.gz"

// TestUnreadablePinRefusesTheOfficialCatalog: a build whose trust pin does not read refuses the
// official catalog rather than reading it unverified.
func TestUnreadablePinRefusesTheOfficialCatalog(t *testing.T) {
	for name, pins := range map[string]catalogtrust.Pins{
		"root that does not read":   {Root: []byte("not an envelope"), Floor: 5},
		"floor pinned with no root": {Floor: 5},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newTrustFixture(t)
			fx.publish(t, 202612041530, fx.release)
			svc := trustTestService(t, fx, 0)
			svc.resolver = catalogResolverFunc(func(_ context.Context, kind string) ([]PluginSource, error) {
				if kind != "plugin" {
					return nil, nil
				}
				return []PluginSource{{Name: "official", URL: officialCatalogFallback + "/index.json"}}, nil
			})
			svc.trust.configure(pins, nil)

			entries, err := svc.listCatalogAll(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 || !svc.officialRefused() {
				t.Fatalf("unreadable pin: want the official catalog refused, got %d entries refused=%v", len(entries), svc.officialRefused())
			}
			status, err := svc.CatalogTrust(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got := status.Sources[0]; got.State != TrustStateRefused || got.Reason != "trust_unreadable" {
				t.Fatalf("status: %+v", got)
			}
		})
	}
}

// TestRefusalWithoutACopyClearsVerifiedRows: once the official source has no usable index, a row
// from the index accepted earlier no longer counts as verified for the installer or the SBOM check.
func TestRefusalWithoutACopyClearsVerifiedRows(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, fx.release)
	svc := trustTestService(t, fx, 0)
	if _, err := svc.listCatalogAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.trustForURL(trustTestDownload); !ok {
		t.Fatal("setup: the accepted row must count as verified")
	}

	svc.trust.verifier.Now = func() time.Time { return time.Now().Add(catalogtrust.TimestampLifetime + time.Hour) }
	if _, err := svc.listCatalogAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !svc.officialRefused() {
		t.Fatal("setup: the expired catalog must be refused with no copy")
	}
	if _, ok := svc.trustForURL(trustTestDownload); ok {
		t.Fatal("a row from an index that is no longer usable still counts as verified")
	}
}

// TestInstallTakesChecksumAndSignatureFromTheVerifiedRow: the install request's own checksum and
// signature are replaced by the signed row's for a URL from the verified index.
func TestInstallTakesChecksumAndSignatureFromTheVerifiedRow(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, fx.release)
	svc := trustTestService(t, fx, 0)
	h := &Handler{svc: svc}

	forged := base64.StdEncoding.EncodeToString(make([]byte, 64))
	got := h.withCatalogStamp(context.Background(), Source{URL: trustTestDownload, Checksum: trustHexSum([]byte("other")), Signature: forged})
	row, _, ok := svc.verifiedRow(trustTestDownload)
	if !ok {
		t.Fatal("setup: the row must be verified")
	}
	if got.Checksum != row.Checksum || got.Signature != row.Signature || got.Checksum != trustHexSum(fx.tarball) {
		t.Fatalf("request checksum/signature survived beside the verified row: %+v", got)
	}
}

// TestCatalogTrustRouteShowsURLsOnlyWithSettingsView: plugins.view sees each source's name and
// state; the source URLs, which the sources API keeps behind settings.view, need that key too.
func TestCatalogTrustRouteShowsURLsOnlyWithSettingsView(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, fx.release)
	svc := trustTestService(t, fx, 0)
	h := NewHandler(nil, svc, nil)

	call := func(seeURLs bool) CatalogTrustSource {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/appstore/plugins/catalog/trust", nil)
		i18n.Middleware(h.catalogTrustHandler(func(*http.Request) bool { return seeURLs })).ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("trust route: %d %s", w.Code, w.Body.String())
		}
		var env struct {
			Data CatalogTrustStatus `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if len(env.Data.Sources) != 1 {
			t.Fatalf("sources: %+v", env.Data)
		}
		return env.Data.Sources[0]
	}

	if s := call(false); s.URL != "" || s.Name != "official" || s.State != TrustStateVerified {
		t.Fatalf("without settings.view: want name and state but no URL, got %+v", s)
	}
	if s := call(true); s.URL != trustTestCatalog+"/index.json" {
		t.Fatalf("with settings.view: want the URL, got %+v", s)
	}
}

// TestCatalogTrustURLGateFailsClosed: a permission check that errors hides the URLs.
func TestCatalogTrustURLGateFailsClosed(t *testing.T) {
	gate := settingsViewGate(func(*http.Request) (bool, error) { return true, errors.New("rbac down") })
	if gate(httptest.NewRequest(http.MethodGet, "/", nil)) {
		t.Fatal("an erroring permission check must not reveal source URLs")
	}
}
