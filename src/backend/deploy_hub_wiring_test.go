// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryStacksServiceTheRootBuildsTakesPartInTheDeployHub: a stacks.Service built without the
// hub deploys with no hooks and fires no events. Every construction in the composition root
// must pass stacks.WithDeployHub, so a deploy through a build, the App Store, the reconciler or
// a workflow node is not the one path that skips them.
func TestEveryStacksServiceTheRootBuildsTakesPartInTheDeployHub(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	boot, err := filepath.Glob(filepath.Join("internal", "bootstrap", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, boot...)
	const call = "stacks.NewService("
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		for from := 0; ; {
			i := strings.Index(src[from:], call)
			if i < 0 {
				break
			}
			start := from + i + len(call)
			depth, end := 1, start
			for ; end < len(src) && depth > 0; end++ {
				switch src[end] {
				case '(':
					depth++
				case ')':
					depth--
				}
			}
			seen++
			if !strings.Contains(src[start:end], "stacks.WithDeployHub(") {
				t.Errorf("%s: %s%s builds a stacks.Service outside the deploy hub", f, call, src[start:end])
			}
			from = end
		}
	}
	if seen == 0 {
		t.Fatal("found no stacks.NewService call in the composition root; the scan is looking in the wrong place")
	}
}
