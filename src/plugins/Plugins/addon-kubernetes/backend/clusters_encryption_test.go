// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestClusterCredentialsRefusedWithoutEncryption keeps a kubeconfig, bearer token or CA
// from being stored in plaintext when the host handed the plugin no encryption service.
func TestClusterCredentialsRefusedWithoutEncryption(t *testing.T) {
	store := &clusterStore{}
	if stored, err := store.encrypt("apiVersion: v1"); !errors.Is(err, errClusterEncryptionUnavailable) {
		t.Fatalf("encrypt without encryption = (%q, %v), want errClusterEncryptionUnavailable", stored, err)
	}
	if _, err := store.decrypt("enc:v1:AAAA"); !errors.Is(err, errClusterEncryptionUnavailable) {
		t.Fatalf("decrypt without encryption = %v, want errClusterEncryptionUnavailable", err)
	}
	if blank, err := store.encrypt(""); err != nil || blank != "" {
		t.Fatalf("an empty credential needs no encryption: (%q, %v)", blank, err)
	}
}

// ringEncryption behaves like the host ring: every seal is a fresh enc:v2: value, and opening
// one returns exactly what was sealed. passThrough makes it hand already-sealed input back
// unchanged, as the host adapter did before the full-rebuild release.
type ringEncryption struct {
	passThrough bool

	mu     sync.Mutex
	sealed map[string]string
}

func (r *ringEncryption) EncryptString(plain string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sealed == nil {
		r.sealed = map[string]string{}
	}
	if r.passThrough && strings.HasPrefix(plain, "enc:v2:") {
		return plain, nil
	}
	cipher := "enc:v2:kid1:" + strconv.Itoa(len(r.sealed))
	r.sealed[cipher] = plain
	return cipher, nil
}

func (r *ringEncryption) DecryptString(cipher string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !strings.HasPrefix(cipher, "enc:") {
		return cipher, nil
	}
	plain, ok := r.sealed[cipher]
	if !ok {
		return "", errors.New("unknown ciphertext")
	}
	return plain, nil
}

// TestUserSuppliedCiphertextIsSealed: a user who has seen another column's ciphertext and pastes
// it as a cluster's bearer token gets that text sealed. The cluster's connection then carries the
// pasted text, never the other column's secret, on create and on update; and a host that hands
// sealed-looking input back unchanged is refused rather than trusted.
func TestUserSuppliedCiphertextIsSealed(t *testing.T) {
	ctx := context.Background()
	store := legacyStore(t)
	enc := &ringEncryption{}
	store.enc = enc
	if err := store.ensureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	victim, err := enc.EncryptString("victim-token")
	if err != nil {
		t.Fatal(err)
	}

	created, err := store.create(ctx, ClusterInput{Name: strp("attacker"), ServerURL: strp("https://evil.example:6443"), BearerToken: strp(victim)})
	if err != nil {
		t.Fatal(err)
	}
	if _, tok, _ := storedCredentials(t, store, created.ID); tok == victim {
		t.Fatalf("create stored the pasted ciphertext verbatim: %q", tok)
	}
	conn, err := store.connection(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if conn.BearerToken != victim {
		t.Fatalf("bearer token opened as %q, want the pasted text %q", conn.BearerToken, victim)
	}

	if _, err := store.update(ctx, created.ID, ClusterInput{BearerToken: strp(victim)}); err != nil {
		t.Fatal(err)
	}
	if conn, err = store.connection(ctx, created.ID); err != nil || conn.BearerToken != victim {
		t.Fatalf("after update the bearer token opened as %q (%v), want the pasted text", conn.BearerToken, err)
	}

	store.enc = &ringEncryption{passThrough: true}
	if _, err := store.create(ctx, ClusterInput{Name: strp("again"), ServerURL: strp("https://evil.example:6443"), BearerToken: strp(victim)}); !errors.Is(err, errClusterCredentialNotSealed) {
		t.Fatalf("a pass-through host = %v, want errClusterCredentialNotSealed", err)
	}
	argo := &argoSettingsStore{enc: &ringEncryption{passThrough: true}}
	if _, err := argo.encrypt(victim); !errors.Is(err, errClusterCredentialNotSealed) {
		t.Fatalf("argocd token through a pass-through host = %v, want errClusterCredentialNotSealed", err)
	}
}
