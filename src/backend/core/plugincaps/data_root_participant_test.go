// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugincaps

import (
	"errors"
	"strings"
	"testing"
)

const dataRootManifest = `schema: "mcharbor.plugin/v1"
slug: addon-demo
adds_permissions:
  - key: "demo.view"
  - key: "demo.manage"
consumes_permissions:
  - "data_root.move"
contributes:
  routes:
    - {method: POST, path: "/api/demo/data-root/apply", requires_permission: "demo.manage"}
    - {method: GET, path: "/api/demo/data-root/status", requires_permission: "demo.view"}
  capabilities:
    - kind: data-root-participant
      mode: delegate
      i18n_ns: demo
      label_key: dataRoot.label
      routes: {apply: "/api/demo/data-root/apply", status: "/api/demo/data-root/status"}
`

// TestDataRootParticipantsAbsentIsEmpty is the absence case: with no participant loaded a move
// plans without plugin workloads, so the accessor answers an empty list, never nil or a panic.
func TestDataRootParticipantsAbsentIsEmpty(t *testing.T) {
	reg := NewRegistry()
	if got := reg.DataRootParticipants(); got == nil || len(got) != 0 {
		t.Fatalf("want an empty, non-nil list, got %#v", got)
	}
	reg.Set("addon-other", []Capability{{Kind: KindHookSubscriber, Events: []string{"image.pulled"}}})
	if got := reg.DataRootParticipants(); len(got) != 0 {
		t.Fatalf("a plugin with no participant must not appear, got %+v", got)
	}
}

// TestDataRootParticipantParsesWholeAndLeavesOnUnload checks what a consumer reads: the mode,
// the routes and the label's namespace, and that the entry goes when the plugin unloads.
func TestDataRootParticipantParsesWholeAndLeavesOnUnload(t *testing.T) {
	caps, err := Parse("addon-demo", []byte(dataRootManifest))
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	reg.Set("addon-demo", caps)
	got := reg.DataRootParticipants()
	if len(got) != 1 {
		t.Fatalf("want one participant, got %+v", got)
	}
	p := got[0]
	if p.Plugin != "addon-demo" || p.Mode != DataRootModeDelegate || p.LabelNS != "demo" || p.LabelKey != "dataRoot.label" {
		t.Fatalf("participant read back wrong: %+v", p)
	}
	if p.Routes["apply"] != "/api/demo/data-root/apply" || p.Routes["status"] != "/api/demo/data-root/status" {
		t.Fatalf("routes read back wrong: %v", p.Routes)
	}
	reg.Remove("addon-demo")
	if len(reg.DataRootParticipants()) != 0 {
		t.Fatal("an unloaded plugin must not stay a participant")
	}
}

// TestDataRootParticipantRefusesABorrowedGate pins the one rule that differs from the drains:
// a route gated on a key the plugin only consumes is refused, even the data_root.move it must consume.
func TestDataRootParticipantRefusesABorrowedGate(t *testing.T) {
	m := strings.Replace(dataRootManifest, `requires_permission: "demo.manage"`, `requires_permission: "data_root.move"`, 1)
	_, err := Parse("addon-demo", []byte(m))
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), `permission "data_root.move" is not in adds_permissions`) {
		t.Fatalf("want a borrowed gate refused, got %v", err)
	}
}
