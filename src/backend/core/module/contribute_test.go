// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

type fakeSink struct {
	got map[string][]string
	err error
}

func (f *fakeSink) RegisterModule(name string, items ...string) error {
	if f.err != nil {
		return f.err
	}
	f.got[name] = append(f.got[name], items...)
	return nil
}

type contributor struct {
	name string
	sink module.Sink[string]
}

func (c contributor) Name() string { return c.name }
func (c contributor) Register(r module.Registrar) error {
	return module.Contribute(r, c.sink, c.name+".a", c.name+".b")
}

func TestContributeRegistersUnderTheModuleName(t *testing.T) {
	sink := &fakeSink{got: map[string][]string{}}
	h := module.NewHost()
	if err := h.Add(contributor{"one", sink}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Plan(); err != nil {
		t.Fatal(err)
	}
	if got := sink.got["one"]; len(got) != 2 || got[0] != "one.a" {
		t.Fatalf("sink got %v", sink.got)
	}
}

func TestContributeFailureFailsThePlanByName(t *testing.T) {
	refused := errors.New("refused key")
	h := module.NewHost()
	if err := h.Add(contributor{"bad", &fakeSink{err: refused}}); err != nil {
		t.Fatal(err)
	}
	_, err := h.Plan()
	if !errors.Is(err, refused) || !strings.Contains(err.Error(), "module bad") {
		t.Fatalf("plan error = %v", err)
	}
	var none module.Sink[string]
	h2 := module.NewHost()
	if err := h2.Add(contributor{"nil", none}); err != nil {
		t.Fatal(err)
	}
	if _, err := h2.Plan(); !errors.Is(err, module.ErrNoSink) {
		t.Fatalf("nil sink: %v", err)
	}
}
