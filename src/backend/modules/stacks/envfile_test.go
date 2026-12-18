// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"strings"
	"testing"
)

func TestRenderEnvFileLeavesOrdinaryValuesByteIdentical(t *testing.T) {
	vars := map[string]string{
		"B_PLAIN": "hello", "A_URL": "https://x.test/a?b=c&d=e", "C_EMPTY": "", "D_DOLLAR": "pa$$word${X}",
		"E_BACKSLASH": `C:\path\n`, "F_MIDQUOTE": `say "hi"`, "G_REF": "${secret:WEB_DB_PASSWORD}", "H_HASH": "a#b",
	}
	want := "A_URL=https://x.test/a?b=c&d=e\nB_PLAIN=hello\nC_EMPTY=\nD_DOLLAR=pa$$word${X}\n" +
		"E_BACKSLASH=C:\\path\\n\nF_MIDQUOTE=say \"hi\"\nG_REF=${secret:WEB_DB_PASSWORD}\nH_HASH=a#b\n"
	if got := renderEnvFile(vars); got != want {
		t.Fatalf("file changed for values that need no quoting:\n got %q\nwant %q", got, want)
	}
}

func TestRenderEnvFileQuotesWhatWouldNotReadBack(t *testing.T) {
	vars := map[string]string{
		"PRIVATE_KEY": "-----BEGIN-----\nabc=def\n-----END-----",
		"CRLF":        "a\r\nb",
		"QUOTED":      `"already" quoted`,
		"SINGLE":      "'x'",
		"PADDED":      "  spaced  ",
		"TRAILING":    "x ",
		"COMMENTY":    "value # not a comment",
		"HASHFIRST":   "#tag",
		"BACKSLASH_Q": `a\"b` + "\nc",
	}
	file := renderEnvFile(vars)
	if !strings.Contains(file, `PRIVATE_KEY="-----BEGIN-----\nabc=def\n-----END-----"`) {
		t.Fatalf("multiline value not written as one quoted line:\n%s", file)
	}
	parsed, err := ParseDotEnv([]byte(file))
	if err != nil || len(parsed.Errors) != 0 {
		t.Fatalf("our parser refused the file: %v %v\n%s", err, parsed.Errors, file)
	}
	got := map[string]string{}
	for _, e := range parsed.Entries {
		got[e.Key] = e.Value
	}
	if len(got) != len(vars) {
		t.Fatalf("read back %d variables, want %d (a value leaked into a variable of its own):\n%s", len(got), len(vars), file)
	}
	for k, want := range vars {
		if got[k] != want {
			t.Errorf("%s read back as %q, want %q", k, got[k], want)
		}
	}
}
