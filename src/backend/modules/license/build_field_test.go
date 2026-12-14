// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/modules/license/licenseclient"
)

func TestSanitizeBuild(t *testing.T) {
	long := strings.Repeat("a", 80)
	cases := map[string]string{
		"202612101013":     "202612101013",
		"  202612101013\n": "202612101013",
		"1.2+rc_3-x":       "1.2+rc_3-x",
		"":                 "",
		"dev":              "",
		"has space":        "",
		"semi;colon":       "",
		"ünï":              "",
		long:               long[:64],
	}
	for in, want := range cases {
		if got := licenseclient.SanitizeBuild(in); got != want {
			t.Errorf("SanitizeBuild(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInstallPingCarriesTheBuild(t *testing.T) {
	_, svc, rec := newPingFixture(t)
	svc.SetBuild("202612101013")
	svc.InstallPing(context.Background())
	var got map[string]any
	if err := json.Unmarshal(rec.bodies[0], &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got["build"] != "202612101013" {
		t.Fatalf("body = %s", rec.bodies[0])
	}
}

func TestInstallPingOmitsAnUnknownBuild(t *testing.T) {
	_, svc, rec := newPingFixture(t)
	svc.SetBuild("dev")
	svc.InstallPing(context.Background())
	var got map[string]any
	if err := json.Unmarshal(rec.bodies[0], &got); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if _, present := got["build"]; present || len(got) != 3 {
		t.Fatalf("body = %s", rec.bodies[0])
	}
}

func TestCheckAndActivateCarryTheBuild(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading body: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Errorf("decoding body: %v", err)
		}
		bodies = append(bodies, m)
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"valid":true}`)); err != nil {
			t.Errorf("writing response: %v", err)
		}
	}))
	defer srv.Close()
	c := licenseclient.New(srv.URL)
	ctx := context.Background()
	if _, err := c.Check(ctx, licenseclient.CheckRequest{Key: "k", Version: "v", Build: "202612101013"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Activate(ctx, licenseclient.ActivateRequest{Key: "k", Version: "v", Build: "bad build!"}); err != nil {
		t.Fatal(err)
	}
	if bodies[0]["build"] != "202612101013" {
		t.Fatalf("check body = %v", bodies[0])
	}
	if _, present := bodies[1]["build"]; present {
		t.Fatalf("an invalid build must be dropped, activate body = %v", bodies[1])
	}
}
