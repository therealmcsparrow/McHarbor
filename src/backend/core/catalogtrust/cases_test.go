// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

type decodeCase struct {
	Valid   bool   `yaml:"valid"`
	Why     string `yaml:"why"`
	Payload string `yaml:"payload"`
}

// TestContractCases runs src/contracts/catalogtrust/cases.yaml, the shared statement of what a
// catalog-trust v1 reader accepts.
func TestContractCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "catalogtrust", "cases.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		PAE []struct {
			Type    string `yaml:"type"`
			Payload string `yaml:"payload"`
			Want    string `yaml:"want"`
		} `yaml:"pae"`
		Root      []decodeCase `yaml:"root"`
		Snapshot  []decodeCase `yaml:"snapshot"`
		Timestamp []decodeCase `yaml:"timestamp"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.PAE) == 0 || len(doc.Root) == 0 || len(doc.Snapshot) == 0 || len(doc.Timestamp) == 0 {
		t.Fatal("cases.yaml lost a section")
	}
	for _, c := range doc.PAE {
		if got := string(PAE(c.Type, []byte(c.Payload))); got != c.Want {
			t.Errorf("PAE(%q, %q) = %q, want %q", c.Type, c.Payload, got, c.Want)
		}
	}
	check := func(kind string, cases []decodeCase, parse func([]byte) error) {
		for _, c := range cases {
			err := parse([]byte(c.Payload))
			if (err == nil) != c.Valid {
				t.Errorf("%s (%s): valid=%v, got err=%v", kind, c.Why, c.Valid, err)
			}
		}
	}
	check("root", doc.Root, func(b []byte) error { _, err := ParseRoot(b); return err })
	check("snapshot", doc.Snapshot, func(b []byte) error { _, err := ParseSnapshot(b); return err })
	check("timestamp", doc.Timestamp, func(b []byte) error { _, err := ParseTimestamp(b); return err })
}
