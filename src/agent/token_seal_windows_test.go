// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestWindowsSealsWithDataProtection runs against the real Windows API: the token survives a round trip,
// is nowhere in the file, and a changed file does not open.
func TestWindowsSealsWithDataProtection(t *testing.T) {
	h, dir := newTokenHost(), t.TempDir()
	h.getenv = func(string) string { return "" }
	if !h.canSeal {
		t.Fatal("this Windows account cannot seal")
	}
	scheme, err := sealAgentToken(context.Background(), h, dir, testTokenA)
	if err != nil || scheme != tokenSchemeDPAPI {
		t.Fatalf("sealAgentToken = %q, %v", scheme, err)
	}
	path := filepath.Join(dir, tokenSealName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var seal tokenSealFile
	if err := json.Unmarshal(raw, &seal); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(seal.Data)
	if err != nil || bytes.Contains(raw, []byte(testTokenA)) || bytes.Contains(data, []byte(testTokenA)) {
		t.Fatalf("the token is readable in the seal (%v)", err)
	}
	res, err := resolveAgentToken(context.Background(), h, dir)
	if err != nil || res.Token != testTokenA || res.Source != tokenSourceSealed || res.Scheme != tokenSchemeDPAPI {
		t.Fatalf("resolveAgentToken = %+v, %v", res, err)
	}
	data[len(data)-5] ^= 1
	seal.Data = base64.StdEncoding.EncodeToString(data)
	if raw, err = json.Marshal(seal); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveAgentToken(context.Background(), h, dir); err == nil {
		t.Fatal("a changed seal opened")
	}
}
