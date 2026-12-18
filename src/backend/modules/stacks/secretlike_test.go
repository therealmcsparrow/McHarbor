// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestSecretLikeSharedCases runs the table the frontend detector runs too, so the two cannot drift.
func TestSecretLikeSharedCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "secretlike", "cases.yaml"))
	if err != nil {
		t.Fatalf("shared cases unreadable: %v", err)
	}
	var set struct {
		Cases []struct {
			Key   string `yaml:"key"`
			Value string `yaml:"value"`
			Want  bool   `yaml:"want"`
		} `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Cases) < 40 {
		t.Fatalf("shared cases shrank to %d; the table only grows", len(set.Cases))
	}
	for _, c := range set.Cases {
		if got := SecretLike(c.Key, c.Value); got != c.Want {
			t.Errorf("SecretLike(%q, %q) = %v, want %v", c.Key, c.Value, got, c.Want)
		}
	}
}

// TestSecretLikeNeverFlagsReferencesOrUUIDs is the property half: whatever the name, a vault
// reference, an interpolation or a UUID is never a nudge.
func TestSecretLikeNeverFlagsReferencesOrUUIDs(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	keys := []string{"DB_PASSWORD", "API_TOKEN", "SECRET", "PRIVATE_KEY", "AUTH", "DSN", "APP", "X"}
	const alpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_"
	for i := 0; i < 2000; i++ {
		key := keys[rng.IntN(len(keys))]
		name := make([]byte, 1+rng.IntN(20))
		name[0] = 'A' + byte(rng.IntN(26))
		for j := 1; j < len(name); j++ {
			name[j] = alpha[rng.IntN(len(alpha))]
		}
		uuid := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", rng.Uint32(), rng.IntN(1<<16), rng.IntN(1<<16), rng.IntN(1<<16), rng.Uint64()&(1<<48-1))
		for _, v := range []string{"${secret:" + string(name) + "}", "${" + string(name) + "}", "prefix-${secret:" + string(name) + "}-suffix", uuid} {
			if SecretLike(key, v) {
				t.Fatalf("SecretLike(%q, %q) flagged a reference or UUID", key, v)
			}
		}
	}
}
