// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package helpermode

import (
	"errors"
	"io"
	"testing"
)

func noop([]string, io.Reader, io.Writer, io.Writer) int { return 0 }

// TestRegisterRefusesBadNamesAndDuplicates: only internal- names register, once each, and an
// unknown name is an ordinary miss.
func TestRegisterRefusesBadNamesAndDuplicates(t *testing.T) {
	if _, ok := Lookup("internal-nothing-here"); ok {
		t.Fatal("nothing registered must be a miss")
	}
	for _, bad := range []string{"self-update-helper", "internal-", ""} {
		if err := Register(bad, noop); !errors.Is(err, ErrInvalidName) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if err := Register("internal-test-entry", nil); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("nil entry: %v", err)
	}
	if err := Register("internal-test-entry", noop); err != nil {
		t.Fatal(err)
	}
	if err := Register("internal-test-entry", noop); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate: %v", err)
	}
	if fn, ok := Lookup("internal-test-entry"); !ok || fn == nil {
		t.Fatal("registered entry not found")
	}
}
