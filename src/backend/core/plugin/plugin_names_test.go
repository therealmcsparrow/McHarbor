// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugin

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoPluginReusesAHostPackageName: the packager adds a file to each plugin that imports
// every core/plugin package by name, so a top-level name that repeats one compiles in the
// plugin's own tests and then fails only when a release is built.
func TestNoPluginReusesAHostPackageName(t *testing.T) {
	taken := map[string]bool{"plugin": true, "contract": true, "host": true, "services": true}
	specs, err := os.ReadDir("specs")
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		taken[spec.Name()] = spec.IsDir()
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "plugins", "Plugins", "*", "backend", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no plugin sources found: %v", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range topLevelNames(parsed) {
			if taken[name] {
				t.Errorf("%s declares %q, the name of a host plugin package; rename it", file, name)
			}
		}
	}
}

func topLevelNames(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				case *ast.ValueSpec:
					for _, name := range s.Names {
						names = append(names, name.Name)
					}
				}
			}
		}
	}
	return names
}
