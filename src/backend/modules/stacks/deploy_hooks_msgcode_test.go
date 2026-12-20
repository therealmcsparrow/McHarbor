// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// TestHookRefusalNamesItsMessageForConsumers: a hook refusal hands out its i18n code and the
// arguments of its message, so GitOps and the workflow node render it in their own language.
func TestHookRefusalNamesItsMessageForConsumers(t *testing.T) {
	byHook := &HookRefusal{Code: ErrStackDeployRefusedByHook, WorkflowName: "pre-flight"}
	if byHook.MsgCode() != string(ErrStackDeployRefusedByHook) || len(byHook.MsgArgs()) != 1 || byHook.MsgArgs()[0] != "pre-flight" {
		t.Fatalf("by hook = %q %v", byHook.MsgCode(), byHook.MsgArgs())
	}
	if got := i18n.Tf(i18n.NL, i18n.MsgCode(byHook.MsgCode()), byHook.MsgArgs()...); got == byHook.Error() || got == "" {
		t.Fatalf("rendered message %q is the English fallback", got)
	}
	guard := &HookRefusal{Code: ErrStackDeployHookRecursion, WorkflowName: "ignored"}
	if guard.MsgCode() != string(ErrStackDeployHookRecursion) || len(guard.MsgArgs()) != 0 {
		t.Fatalf("loop guard = %q %v, want no message arguments", guard.MsgCode(), guard.MsgArgs())
	}
}
