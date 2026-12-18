// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseDotEnvTable(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		want     map[string]string
		order    []string
		warnings []string // "line:code"
		errs     []string // "line:code"
	}{
		{name: "plain", in: "A=1\nB=two", want: map[string]string{"A": "1", "B": "two"}, order: []string{"A", "B"}},
		{name: "comments and blanks", in: "# c\n\nA=1 # trailing\n  # indented\n", want: map[string]string{"A": "1"}},
		{name: "export prefix", in: "export A=1\nexport   B=\"x\"", want: map[string]string{"A": "1", "B": "x"}},
		{name: "single quotes literal", in: `A='a\nb $X "q"'`, want: map[string]string{"A": `a\nb $X "q"`}},
		{name: "double quotes escapes", in: `A="a\nb\"c\\d\te"`, want: map[string]string{"A": "a\nb\"c\\d\te"}},
		{name: "hash inside quotes kept", in: `A="x # y"`, want: map[string]string{"A": "x # y"}},
		{name: "hash without space kept unquoted", in: "A=x#y", want: map[string]string{"A": "x#y"}},
		{name: "empty value", in: "A=\nB=\"\"\nC=''", want: map[string]string{"A": "", "B": "", "C": ""}},
		{name: "multiline double quoted", in: "A=\"line1\nline2\"\nB=2", want: map[string]string{"A": "line1\nline2", "B": "2"}},
		{name: "var reference stays literal", in: "A=${B}-x\nC=\"$D\"", want: map[string]string{"A": "${B}-x", "C": "$D"}},
		{name: "spaces around equals", in: "A = 1", want: map[string]string{"A": "1"}},
		{name: "crlf", in: "A=1\r\nB=\"x\"\r\n", want: map[string]string{"A": "1", "B": "x"}},
		{name: "bom", in: "\xef\xbb\xbfA=1", want: map[string]string{"A": "1"}},
		{name: "duplicate last wins", in: "A=1\nB=2\nA=3", want: map[string]string{"A": "3", "B": "2"}, order: []string{"A", "B"}, warnings: []string{"3:duplicate_key"}},
		{name: "invalid name", in: "A=1\n1BAD=2\nOK=3", want: map[string]string{"A": "1", "OK": "3"}, errs: []string{"2:invalid_name"}},
		{name: "name with dash", in: "A-B=1", want: map[string]string{}, errs: []string{"1:invalid_name"}},
		{name: "no equals", in: "JUSTAKEY", want: map[string]string{}, errs: []string{"1:missing_equals"}},
		{name: "unterminated quote", in: "A=\"abc\nB=2", want: map[string]string{}, errs: []string{"1:unterminated_quote"}},
		{name: "unterminated single", in: "A='abc", want: map[string]string{}, errs: []string{"1:unterminated_quote"}},
		{name: "junk after closing quote", in: `A="x" y`, want: map[string]string{}, errs: []string{"1:trailing_text"}},
		{name: "comment after closing quote", in: `A="x" # note`, want: map[string]string{"A": "x"}},
		{name: "text after a multiline value is not re-read as variables", in: "PRIVATE_KEY=\"line1\nabc=def\nline3\" x\nNEXT=1", want: map[string]string{"NEXT": "1"}, errs: []string{"1:trailing_text"}},
		{name: "trailing spaces on the first line of a multiline value", in: "A=\"x   \ny\"", want: map[string]string{"A": "x   \ny"}},
		{name: "nul inside a multiline value refuses it whole", in: "A=\"x\ny\x00\nz=1\"\nB=2", want: map[string]string{"B": "2"}, errs: []string{"1:invalid_character"}},
		{name: "nul byte", in: "A=1\x00", want: map[string]string{}, errs: []string{"1:invalid_character"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseDotEnv([]byte(tc.in))
			if err != nil {
				t.Fatalf("unexpected hard error: %v", err)
			}
			gotMap := map[string]string{}
			for _, e := range got.Entries {
				gotMap[e.Key] = e.Value
			}
			if fmt.Sprint(gotMap) != fmt.Sprint(tc.want) {
				t.Fatalf("entries = %v, want %v", gotMap, tc.want)
			}
			if tc.order != nil {
				var keys []string
				for _, e := range got.Entries {
					keys = append(keys, e.Key)
				}
				if strings.Join(keys, ",") != strings.Join(tc.order, ",") {
					t.Fatalf("order = %v, want %v", keys, tc.order)
				}
			}
			if g, w := diagList(got.Warnings), strings.Join(tc.warnings, ","); g != w {
				t.Fatalf("warnings = %q, want %q", g, w)
			}
			if g, w := diagList(got.Errors), strings.Join(tc.errs, ","); g != w {
				t.Fatalf("errors = %q, want %q", g, w)
			}
		})
	}
}

func diagList(ds []EnvDiagnostic) string {
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%d:%s", d.Line, d.Code))
	}
	return strings.Join(out, ",")
}

func TestParseDotEnvEntryLines(t *testing.T) {
	got, err := ParseDotEnv([]byte("# c\nA=\"x\ny\"\nB=2"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Entries[0].Line != 2 || got.Entries[1].Line != 4 {
		t.Fatalf("lines = %d,%d, want 2,4", got.Entries[0].Line, got.Entries[1].Line)
	}
}

func TestParseDotEnvKeepsTheFirstHundredFindingsAndCountsAll(t *testing.T) {
	got, err := ParseDotEnv([]byte(strings.Repeat("1bad=x\n", 250)))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Errors) != EnvImportMaxDiagnostics || got.ErrorTotal != 250 {
		t.Fatalf("kept %d of %d errors, want %d of 250", len(got.Errors), got.ErrorTotal, EnvImportMaxDiagnostics)
	}
}

func TestParseDotEnvCaps(t *testing.T) {
	if _, err := ParseDotEnv([]byte(strings.Repeat("A", EnvImportMaxBytes+1))); !errors.Is(err, ErrEnvImportTooLarge) {
		t.Fatalf("oversize: err = %v, want ErrEnvImportTooLarge", err)
	}
	atCap := strings.Repeat("#", EnvImportMaxBytes)
	if _, err := ParseDotEnv([]byte(atCap)); err != nil {
		t.Fatalf("exactly 1 MiB must parse: %v", err)
	}
	var b strings.Builder
	for i := 0; i < EnvImportMaxVars+1; i++ {
		fmt.Fprintf(&b, "K%d=1\n", i)
	}
	if _, err := ParseDotEnv([]byte(b.String())); !errors.Is(err, ErrEnvImportTooMany) {
		t.Fatalf("too many: err = %v, want ErrEnvImportTooMany", err)
	}
	b.Reset()
	for i := 0; i < EnvImportMaxVars; i++ {
		fmt.Fprintf(&b, "K%d=1\n", i)
	}
	got, err := ParseDotEnv([]byte(b.String()))
	if err != nil || len(got.Entries) != EnvImportMaxVars {
		t.Fatalf("exactly %d must parse: n=%d err=%v", EnvImportMaxVars, len(got.Entries), err)
	}
}
