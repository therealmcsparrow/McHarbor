// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"os"
	"regexp"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

func TestEveryAgentErrorCodeMapsToItsOwnCode(t *testing.T) {
	want := map[string]i18n.MsgCode{
		"invalid_path":         ErrDataRootInvalidPath,
		"network_filesystem":   ErrDataRootNetworkFilesystem,
		"cancelled":            ErrDataRootCancelled,
		"failed":               ErrDataRootAgentFailed,
		"denied_path":          ErrDataRootDeniedPath,
		"not_mounted_in_agent": ErrDataRootNotMounted,
		"root_mismatch":        ErrDataRootRootMismatch,
	}
	for agentCode, code := range want {
		if got := CodeForAgent(agentCode); got != code {
			t.Fatalf("%s -> %s, want %s", agentCode, got, code)
		}
	}
	// The agent's closed set, read from its source so a code it adds cannot fall through unmapped.
	var src []byte
	for _, f := range []string{"dataroot_validate.go", "dataroot_journal.go"} {
		b, err := os.ReadFile("../../../agent/" + f)
		if err != nil {
			t.Skipf("agent source not beside the backend: %v", err)
		}
		src = append(src, b...)
	}
	codes := regexp.MustCompile(`dataRootCode\w+\s*=\s*"([a-z_]+)"`).FindAllSubmatch(src, -1)
	if len(codes) == 0 {
		t.Fatal("no dataRootCode constants found in the agent source")
	}
	for _, m := range codes {
		if _, ok := agentCodes[string(m[1])]; !ok {
			t.Fatalf("agent code %q has no i18n code", m[1])
		}
	}
	for _, code := range []i18n.MsgCode{ErrDataRootNetworkFilesystem, ErrDataRootCancelled, ErrDataRootWarningsNotAcknowledged, ErrDataRootRootMismatch, ErrDataRootHealthUnknown} {
		for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
			if dataRootMessages[lang][code] == "" {
				t.Fatalf("%s has no %s text", code, lang)
			}
		}
	}
}
