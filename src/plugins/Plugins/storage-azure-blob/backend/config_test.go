// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// testKey is a syntactically valid account key (base64), not a real one.
const testKey = "c2VjcmV0LWFjY291bnQta2V5LWZvci10ZXN0cw=="

var fixedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func baseCfg(extra map[string]string) map[string]string {
	m := map[string]string{
		cfgAccountName: "myaccount",
		cfgContainer:   "backups",
		cfgAuthMethod:  authAccountKey,
		cfgAccountKey:  testKey,
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestParseConfigAuthMethodSelection(t *testing.T) {
	cases := []struct {
		name    string
		cfg     map[string]string
		want    string
		wantErr string // substring naming the offending field
	}{
		{"account key", baseCfg(nil), authAccountKey, ""},
		{"default method is account key", baseCfg(map[string]string{cfgAuthMethod: ""}), authAccountKey, ""},
		{"account key missing", baseCfg(map[string]string{cfgAccountKey: ""}), "", cfgAccountKey},
		{"account key not base64", baseCfg(map[string]string{cfgAccountKey: "not base64!!"}), "", "base64"},
		{"sas ok with leading question mark", baseCfg(map[string]string{cfgAuthMethod: authSAS, cfgSASToken: "?sv=2022-11-02&sig=abc&se=2027-01-01T00:00:00Z"}), authSAS, ""},
		{"sas missing", baseCfg(map[string]string{cfgAuthMethod: authSAS}), "", cfgSASToken},
		{"sas without signature", baseCfg(map[string]string{cfgAuthMethod: authSAS, cfgSASToken: "sv=2022-11-02&se=2027-01-01"}), "", "sig"},
		{"sas expired", baseCfg(map[string]string{cfgAuthMethod: authSAS, cfgSASToken: "sv=1&sig=abc&se=2026-01-01T00:00:00Z"}), "", "expired"},
		{"entra ok", baseCfg(map[string]string{cfgAuthMethod: authEntraID, cfgTenantID: "t", cfgClientID: "c", cfgClientSecret: "s"}), authEntraID, ""},
		{"entra no tenant", baseCfg(map[string]string{cfgAuthMethod: authEntraID, cfgClientID: "c", cfgClientSecret: "s"}), "", cfgTenantID},
		{"entra no client id", baseCfg(map[string]string{cfgAuthMethod: authEntraID, cfgTenantID: "t", cfgClientSecret: "s"}), "", cfgClientID},
		{"entra no secret", baseCfg(map[string]string{cfgAuthMethod: authEntraID, cfgTenantID: "t", cfgClientID: "c"}), "", cfgClientSecret},
		{"unknown method", baseCfg(map[string]string{cfgAuthMethod: "kerberos"}), "", "unknown value"},
		{"bad account", baseCfg(map[string]string{cfgAccountName: "My_Account"}), "", cfgAccountName},
		{"bad container", baseCfg(map[string]string{cfgContainer: "Bad--Name"}), "", cfgContainer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseConfig(tc.cfg, fixedNow)
			if tc.wantErr != "" {
				var ce *configError
				if !errors.As(err, &ce) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want config error mentioning %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.auth != tc.want {
				t.Fatalf("auth = %q, want %q", got.auth, tc.want)
			}
		})
	}
}

func TestParseConfigEndpoint(t *testing.T) {
	def, err := parseConfig(baseCfg(nil), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := def.containerURL(); got != "https://myaccount.blob.core.windows.net/backups" {
		t.Fatalf("default container URL = %s", got)
	}
	ov, err := parseConfig(baseCfg(map[string]string{cfgEndpoint: "http://127.0.0.1:10000/myaccount/"}), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := ov.containerURL(); got != "http://127.0.0.1:10000/myaccount/backups" {
		t.Fatalf("override container URL = %s", got)
	}
	for _, bad := range []string{"ftp://x", "not a url", "https://u:p@host", "https://host/?sig=1"} {
		if _, err := parseConfig(baseCfg(map[string]string{cfgEndpoint: bad}), fixedNow); err == nil {
			t.Errorf("endpoint %q accepted", bad)
		}
	}
	if _, err := parseConfig(baseCfg(map[string]string{cfgAuthorityHost: "http://login.example"}), fixedNow); err == nil {
		t.Error("plain http authority host accepted")
	}
}

func TestPrefixAppliedToEveryKey(t *testing.T) {
	c, err := parseConfig(baseCfg(map[string]string{cfgPrefix: "/prod\\daily/"}), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if c.prefix != "prod/daily/" {
		t.Fatalf("prefix = %q", c.prefix)
	}
	got, err := c.blobName("/2026/db.tar.gz")
	if err != nil || got != "prod/daily/2026/db.tar.gz" {
		t.Fatalf("blobName = %q, %v", got, err)
	}
	if _, err := c.blobName("../escape"); err == nil {
		t.Fatal("traversal key accepted")
	}
	if _, err := c.blobName(""); err == nil {
		t.Fatal("empty key accepted")
	}
	if _, err := parseConfig(baseCfg(map[string]string{cfgPrefix: "a/../b"}), fixedNow); err == nil {
		t.Fatal("traversal prefix accepted")
	}
}

func TestRedactRemovesEverySecret(t *testing.T) {
	c, err := parseConfig(baseCfg(map[string]string{cfgAuthMethod: authEntraID, cfgTenantID: "t", cfgClientID: "c", cfgClientSecret: "hunter2-secret"}), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	c.accountKey, c.sasToken = testKey, "sig=SECRETSIG"
	out := c.redact("a " + testKey + " b hunter2-secret c sig=SECRETSIG")
	for _, s := range []string{testKey, "hunter2-secret", "SECRETSIG"} {
		if strings.Contains(out, s) {
			t.Fatalf("redacted text still contains %q: %s", s, out)
		}
	}
}
