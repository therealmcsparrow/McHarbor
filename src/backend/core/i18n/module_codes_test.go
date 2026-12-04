// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

import (
	"errors"
	"testing"
)

func sixLangs(code MsgCode, text string) Messages {
	out := Messages{}
	for _, l := range Supported() {
		out[l] = map[MsgCode]string{code: text + " " + string(l)}
	}
	return out
}

func freshTarget() map[Lang]map[MsgCode]string {
	t := map[Lang]map[MsgCode]string{}
	for _, l := range Supported() {
		t[l] = map[MsgCode]string{}
	}
	t[EN]["err.core.thing"] = "core"
	return t
}

func TestModuleMessagesFoldIntoTheTarget(t *testing.T) {
	target := freshTarget()
	r := NewModuleMessageRegistry(target)
	if len(r.Codes()) != 0 {
		t.Fatal("a new registry lists codes")
	}
	if err := r.RegisterModule("zeta", sixLangs("err.zeta.b", "z")); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterModule("alpha", sixLangs("err.alpha.a", "a")); err != nil {
		t.Fatal(err)
	}
	if got := target[NL]["err.alpha.a"]; got != "a nl" {
		t.Fatalf("NL message = %q", got)
	}
	if got := r.Codes(); len(got) != 2 || got[0] != "err.alpha.a" || got[1] != "err.zeta.b" {
		t.Fatalf("codes are not sorted: %v", got)
	}
	if r.Owner("err.zeta.b") != "zeta" || r.Owner("err.core.thing") != "" {
		t.Fatal("owner lookup is wrong")
	}
}

func TestModuleMessagesRefuseDuplicatesAndGaps(t *testing.T) {
	target := freshTarget()
	r := NewModuleMessageRegistry(target)
	if err := r.RegisterModule("first", sixLangs("err.first.x", "x")); err != nil {
		t.Fatal(err)
	}
	var dup *DuplicateCodeError
	if err := r.RegisterModule("second", sixLangs("err.core.thing", "y")); !errors.As(err, &dup) || dup.Owner != "core" {
		t.Fatalf("core code: got %v", err)
	}
	if err := r.RegisterModule("second", sixLangs("err.first.x", "y")); !errors.As(err, &dup) || dup.Owner != "first" {
		t.Fatalf("other module's code: got %v", err)
	}
	if err := r.RegisterModule("second", sixLangs("err.s.x", "a"), sixLangs("err.s.x", "b")); !errors.As(err, &dup) || dup.Owner != "second" {
		t.Fatalf("repeated in one call: got %v", err)
	}
	gap := sixLangs("err.s.gap", "g")
	delete(gap, PT)
	var missing *MissingTranslationError
	if err := r.RegisterModule("second", gap); !errors.As(err, &missing) || missing.Lang != PT {
		t.Fatalf("missing PT: got %v", err)
	}
	if _, leaked := target[EN]["err.s.gap"]; leaked {
		t.Fatal("a refused registration leaked into the target")
	}
	if !errors.Is(r.RegisterModule("", sixLangs("err.n.x", "n")), ErrNoModuleName) {
		t.Fatal("a nameless registration was accepted")
	}
}

// TestHostModuleMessagesReachT checks the host registry writes into the maps T() reads.
func TestHostModuleMessagesReachT(t *testing.T) {
	const code MsgCode = "err.i18n_probe.reach"
	t.Cleanup(func() {
		for _, l := range Supported() {
			delete(translations[l], code)
		}
		delete(ModuleMessages.owner, code)
	})
	if err := ModuleMessages.RegisterModule("i18n_probe", sixLangs(code, "probe")); err != nil {
		t.Fatal(err)
	}
	if got := T(DE, code); got != "probe de" {
		t.Fatalf("T(DE) = %q", got)
	}
}
