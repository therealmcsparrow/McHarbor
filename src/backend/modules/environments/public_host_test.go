// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

func TestValidatePublicHost(t *testing.T) {
	good := map[string]string{
		"":                 "",
		"   ":              "",
		"nas.lan":          "nas.lan",
		" NAS.Lan ":        "nas.lan",
		"nas.lan:8443":     "nas.lan:8443",
		"192.168.1.5":      "192.168.1.5",
		"192.168.1.5:80":   "192.168.1.5:80",
		"[::1]":            "[::1]",
		"[2001:DB8::1]:99": "[2001:db8::1]:99",
		"2001:db8::1":      "[2001:db8::1]",
		"a-b.example.com":  "a-b.example.com",
	}
	for in, want := range good {
		got, err := ValidatePublicHost(in)
		if err != nil || got != want {
			t.Errorf("ValidatePublicHost(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"http://nas.lan", "nas.lan/path", "user@nas.lan", "nas.lan?x=1", "nas.lan#f", "nas lan",
		"nas.lan:0", "nas.lan:65536", "nas.lan:80a", "nas.lan:", ":80", "-nas.lan", "nas-.lan", "nas..lan",
		"[::1", "[::1]x", "[1.2.3.4]", "[fe80::1%eth0]", "{{host}}", "nas_lan", "nas.lan:08",
	}
	for _, in := range bad {
		if got, err := ValidatePublicHost(in); err == nil {
			t.Errorf("ValidatePublicHost(%q) = %q, want an error", in, got)
		}
	}
}

func TestPublicHostColumnRoundTrips(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing database: %v", err)
		}
	})
	ctx := context.Background()
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"e1", "e2"} {
		if _, err := database.ExecContext(ctx, `INSERT INTO environments (id, name, connection_type) VALUES (?, ?, 'socket')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	s := &Service{db: database}
	if got, err := s.publicHostFor(ctx, "e1"); err != nil || got != "" {
		t.Fatalf("default public host = %q, %v; want empty", got, err)
	}
	if err := s.setPublicHost(ctx, "e1", "nas.lan:8443"); err != nil {
		t.Fatal(err)
	}
	all, err := s.publicHostsByEnv(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all["e1"] != "nas.lan:8443" {
		t.Fatalf("publicHostsByEnv = %v", all)
	}
	if err := s.setPublicHost(ctx, "e1", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := s.publicHostFor(ctx, "e1"); err != nil || got != "" {
		t.Fatalf("cleared public host = %q, %v", got, err)
	}
}
