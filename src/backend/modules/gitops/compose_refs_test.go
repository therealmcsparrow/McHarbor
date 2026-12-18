// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestComposeReferencesSeesWhatComposeWouldProduce(t *testing.T) {
	cases := []struct {
		name    string
		compose string
		want    string
	}{
		{"plain", "services:\n  a:\n    environment:\n      X: ${secret:PLAIN}\n", "PLAIN"},
		{"a $$ escape becomes a live reference", "services:\n  a:\n    environment:\n      X: $${secret:ESCAPED}\n", "ESCAPED"},
		{"a YAML escape hides the dollar from a raw scan", "services:\n  a:\n    environment:\n      X: \"\\x24\\x24{secret:YAMLESC}\"\n", "YAMLESC"},
		{"a default of $$ glued to the rest", "services:\n  a:\n    environment:\n      X: ${U:-$$}{secret:DEFAULT}\n", "DEFAULT"},
		{"a reference inside a default", "services:\n  a:\n    environment:\n      X: ${U:-${secret:NESTED}}\n", "NESTED"},
		{"a variable that may hold a dollar", "services:\n  a:\n    environment:\n      X: ${D}{secret:VIAVAR}\n", "VIAVAR"},
		{"an unbraced variable that may hold a dollar", "services:\n  a:\n    environment:\n      - X=$D{secret:UNBRACED}\n", "UNBRACED"},
		{"a key", "services:\n  a:\n    labels:\n      \"${secret:INKEY}\": x\n", "INKEY"},
		{"text that is not YAML is still scanned", "{{{ ${secret:BROKEN}", "BROKEN"},
		{"a later YAML document", "services: {}\n---\nx: \"\\x24\\x24{secret:SECONDDOC}\"\n", "SECONDDOC"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := composeReferences(tc.compose)
			if err != nil || !slices.Contains(got, tc.want) {
				t.Fatalf("composeReferences = %v, %v; want it to include %s", got, err, tc.want)
			}
		})
	}
	if got, err := composeReferences("services:\n  a:\n    image: nginx:${TAG:-1.27}\n    ports: [\"${PORT:-80}:80\"]\n"); len(got) != 0 || err != nil {
		t.Fatalf("ordinary interpolation reported %v, %v", got, err)
	}
}

// manyDocuments is n YAML documents, the last carrying an escaped reference.
func manyDocuments(n int) string {
	var b strings.Builder
	for i := 1; i < n; i++ {
		b.WriteString("a: 1\n---\n")
	}
	b.WriteString("x: \"\\x24\\x24{secret:LASTDOC}\"\n")
	return b.String()
}

func TestComposeReferencesRefusesAFileItCannotReadToTheEnd(t *testing.T) {
	refs, err := composeReferences(manyDocuments(maxComposeDocuments))
	if err != nil || !slices.Contains(refs, "LASTDOC") {
		t.Fatalf("%d documents: %v, %v; want the last one scanned", maxComposeDocuments, refs, err)
	}
	if _, err := composeReferences(manyDocuments(maxComposeDocuments + 1)); !errors.Is(err, errComposeTooManyDocuments) {
		t.Fatalf("%d documents: %v, want the file refused", maxComposeDocuments+1, err)
	}
}

func TestPushRefusesACompose65Documents(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "DB_PASSWORD")
	pushWebFiles(t, h, manyDocuments(65), "")
	status, msg := pushResult(t, h)
	if status != resultFailed || !strings.Contains(msg, string(ErrGitopsComposeTooManyDocuments)) || !strings.Contains(msg, "64") {
		t.Fatalf("status=%s message=%q, want a refusal naming the 64-document limit", status, msg)
	}
	if got := h.red.called(); len(got) != 0 {
		t.Fatalf("a refused push deployed: %v", got)
	}
}

func TestPushRefusesAYAMLEscapedReference(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "DB_PASSWORD")
	pushWebFiles(t, h, "services:\n  a:\n    environment:\n      X: \"\\x24\\x24{secret:PROD_ROOT}\"\n", "")
	status, msg := pushResult(t, h)
	assertRefusal(t, status, msg, "web", "PROD_ROOT")
}
