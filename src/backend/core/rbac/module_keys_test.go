// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// moduleDeclaredKeys reads every rbac.Permission constant the modules declare from source.
// This package cannot import the modules, so its tests would otherwise see a catalog without
// them; cmd/permdump links them for real and checks the generated frontend file.
func moduleDeclaredKeys(t *testing.T) map[string]bool {
	t.Helper()
	root := filepath.Join("..", "..", "modules")
	out := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || !isRBACPermission(vs.Type) {
					continue
				}
				for _, v := range vs.Values {
					if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if key, err := strconv.Unquote(lit.Value); err == nil {
							out[key] = true
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading module permission constants: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("parsed zero module permission constants; the parser is broken, not the modules")
	}
	return out
}

func isRBACPermission(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Permission" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "rbac"
}
