// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package api_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// corePackagePrefix is the import path prefix of every host core package.
const corePackagePrefix = "github.com/therealmcsparrow/mcharbor/core/"

// layersBaselineMax is the edge count the baseline held when it was frozen on
// 2026-12-03. It may only go down: lower it when an edge is removed, never raise it.
const layersBaselineMax = 0

// layerRank orders the core layers; imports may only point to an equal or lower rank.
var layerRank = map[string]int{"prims": 0, "infra": 1, "platform": 2, "host": 3, "extension": 4}

// sidewaysChecked lists the layers where an import into a sibling family is a
// coupling. Primitives and infra lean on each other freely, and extension
// packages are features waiting to leave core.
var sidewaysChecked = map[string]bool{"platform": true, "host": true}

var layerMarker = regexp.MustCompile(`(?m)\bLayer:\s*([a-z]+)\.`)

// corePkg is one core package as the layers check sees it.
type corePkg struct {
	Path    string
	Dir     string
	Files   []string
	Imports []string
}

// layerBaseline is the parsed api/layers_baseline.txt sidecar.
type layerBaseline struct {
	Layers map[string]string
	Edges  map[string]bool
}

// layerEdge is one core->core import that breaks the layer order.
type layerEdge struct {
	From, To, Kind string
}

// Key renders the edge in the baseline file's form.
func (e layerEdge) Key() string { return e.From + " -> " + e.To }

func readLayerBaseline(t *testing.T, path string) layerBaseline {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			t.Errorf("close %s: %v", path, cerr)
		}
	}()
	b := layerBaseline{Layers: map[string]string{}, Edges: map[string]bool{}}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 3 && fields[0] == "layer":
			b.Layers[fields[1]] = fields[2]
		case len(fields) == 4 && fields[0] == "edge" && fields[2] == "->":
			b.Edges[fields[1]+" -> "+fields[3]] = true
		default:
			t.Fatalf("%s:%d: want `layer <pkg> <layer>` or `edge <from> -> <to>`, got %q", path, n, line)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func listCorePackages(t *testing.T) []corePkg {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-e", "-f",
		`{{.ImportPath}}|{{.Dir}}|{{join .GoFiles ","}}|{{join .Imports " "}}`, "./core/...")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=auto")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./core/...: %v", err)
	}
	var pkgs []corePkg
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "|", 4)
		if len(parts) != 4 || !strings.HasPrefix(parts[0], corePackagePrefix) {
			continue
		}
		p := corePkg{Path: shortCore(parts[0]), Dir: parts[1]}
		if parts[2] != "" {
			p.Files = strings.Split(parts[2], ",")
		}
		for _, imp := range strings.Fields(parts[3]) {
			if strings.HasPrefix(imp, corePackagePrefix) {
				p.Imports = append(p.Imports, shortCore(imp))
			}
		}
		pkgs = append(pkgs, p)
	}
	return pkgs
}

// shortCore trims the module path so "…/mcharbor/core/rbac" reads "core/rbac".
func shortCore(importPath string) string {
	return "core/" + strings.TrimPrefix(importPath, corePackagePrefix)
}

// coreFamily is the top-level core directory; subpackages share their parent's
// family, so core/demo/estate -> core/demo is never sideways.
func coreFamily(pkg string) string {
	rest := strings.TrimPrefix(pkg, "core/")
	name, _, _ := strings.Cut(rest, "/")
	return "core/" + name
}

// sidecarLayer resolves pkg's layer from the sidecar, nearest ancestor first.
func sidecarLayer(b layerBaseline, pkg string) (string, bool) {
	for p := pkg; strings.HasPrefix(p, "core/"); {
		if l, ok := b.Layers[p]; ok {
			return l, true
		}
		i := strings.LastIndex(p, "/")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return "", false
}

// overlaySource maps a file path to the stand-in `go -overlay` (via GOFLAGS) gives it,
// so the check reads what `go list` saw; that is how the test is proven to fail
// without writing a probe file into core/.
func overlaySource(path string) string {
	for _, flag := range strings.Fields(os.Getenv("GOFLAGS")) {
		file, ok := strings.CutPrefix(flag, "-overlay=")
		if !ok {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return path
		}
		var ov struct{ Replace map[string]string }
		if json.Unmarshal(raw, &ov) != nil {
			return path
		}
		for from, to := range ov.Replace {
			if filepath.Clean(from) == filepath.Clean(path) {
				return to
			}
		}
	}
	return path
}

// docLayer reads a `Layer: <name>.` marker from the package doc comment, the
// opt-in form for packages that are not plugin-linked (code-comments.md).
func docLayer(p corePkg) (string, error) {
	fset := token.NewFileSet()
	for _, name := range p.Files {
		f, err := parser.ParseFile(fset, overlaySource(filepath.Join(p.Dir, name)), nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return "", fmt.Errorf("parse %s: %w", name, err)
		}
		if f.Doc == nil {
			continue
		}
		if m := layerMarker.FindStringSubmatch(f.Doc.Text()); m != nil {
			return m[1], nil
		}
	}
	return "", nil
}

// layerExceptions returns the imports in p carrying a `// layer exception: <reason>` marker.
func layerExceptions(p corePkg) (map[string]bool, error) {
	out := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range p.Files {
		f, err := parser.ParseFile(fset, overlaySource(filepath.Join(p.Dir, name)), nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		for _, spec := range f.Imports {
			if spec.Comment == nil {
				continue
			}
			text := spec.Comment.Text()
			i := strings.Index(text, "layer exception:")
			if i < 0 || strings.TrimSpace(text[i+len("layer exception:"):]) == "" {
				continue
			}
			path, err := strconv.Unquote(spec.Path.Value)
			if err == nil && strings.HasPrefix(path, corePackagePrefix) {
				out[shortCore(path)] = true
			}
		}
	}
	return out, nil
}

// layerViolations returns every upward import, and every sideways import inside
// a checked layer, between two core families. It is pure so the order can be tested.
func layerViolations(pkgs []corePkg, layers map[string]string) []layerEdge {
	var out []layerEdge
	seen := map[string]bool{}
	for _, p := range pkgs {
		from, ok := layers[p.Path]
		if !ok {
			continue
		}
		for _, imp := range p.Imports {
			if coreFamily(imp) == coreFamily(p.Path) {
				continue
			}
			to, ok := layers[imp]
			if !ok {
				continue
			}
			kind := ""
			switch {
			case layerRank[to] > layerRank[from]:
				kind = "upward"
			case layerRank[to] == layerRank[from] && sidewaysChecked[from]:
				kind = "sideways"
			}
			e := layerEdge{From: p.Path, To: imp, Kind: kind}
			if kind != "" && !seen[e.Key()] {
				seen[e.Key()] = true
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// TestLayers fails when a core package declares no layer, or imports upward or
// sideways outside api/layers_baseline.txt without a `// layer exception:` marker.
// The baseline may only shrink: a listed edge that is gone fails until it is deleted.
func TestLayers(t *testing.T) {
	base := readLayerBaseline(t, "layers_baseline.txt")
	pkgs := listCorePackages(t)
	if len(pkgs) == 0 {
		t.Fatal("go list ./core/... returned no packages")
	}
	layers := map[string]string{}
	var problems []string
	for _, p := range pkgs {
		doc, err := docLayer(p)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", p.Path, err))
			continue
		}
		side, hasSide := sidecarLayer(base, p.Path)
		layer := doc
		switch {
		case doc != "" && hasSide && doc != side:
			problems = append(problems, fmt.Sprintf("%s: package doc says Layer: %s. but layers_baseline.txt says %s", p.Path, doc, side))
		case doc == "" && hasSide:
			layer = side
		case doc == "":
			problems = append(problems, fmt.Sprintf("%s: no layer; end its package doc with `Layer: <name>.` or add `layer %s <name>` to api/layers_baseline.txt (plugin-linked packages: sidecar only)", p.Path, p.Path))
			continue
		}
		if _, ok := layerRank[layer]; !ok {
			problems = append(problems, fmt.Sprintf("%s: unknown layer %q (want prims, infra, platform, host or extension)", p.Path, layer))
			continue
		}
		layers[p.Path] = layer
	}

	exempt := map[string]bool{}
	for _, p := range pkgs {
		ex, err := layerExceptions(p)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", p.Path, err))
			continue
		}
		for to := range ex {
			exempt[p.Path+" -> "+to] = true
		}
	}

	live := map[string]bool{}
	for _, e := range layerViolations(pkgs, layers) {
		if exempt[e.Key()] {
			continue
		}
		live[e.Key()] = true
		if !base.Edges[e.Key()] {
			problems = append(problems, fmt.Sprintf("new %s import %s (%s -> %s): use a port, or mark the import `// layer exception: <reason>` (modular-core.md)",
				e.Kind, e.Key(), layers[e.From], layers[e.To]))
		}
	}
	for edge := range base.Edges {
		if !live[edge] {
			problems = append(problems, fmt.Sprintf("baseline edge %s no longer exists: delete its line from api/layers_baseline.txt and lower layersBaselineMax", edge))
		}
	}
	if len(base.Edges) > layersBaselineMax {
		problems = append(problems, fmt.Sprintf("layers_baseline.txt lists %d edges, above layersBaselineMax=%d: the baseline may only shrink", len(base.Edges), layersBaselineMax))
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		t.Errorf("%d layer problem(s):\n  %s", len(problems), strings.Join(problems, "\n  "))
	}
}

// TestLayerViolationsOrder pins the rule itself: down is free, up always fails,
// sideways fails only in platform and host, and a family never violates itself.
func TestLayerViolationsOrder(t *testing.T) {
	layers := map[string]string{
		"core/a": "prims", "core/b": "infra", "core/c": "platform", "core/d": "platform",
		"core/e": "host", "core/e/sub": "host", "core/f": "infra",
	}
	pkgs := []corePkg{
		{Path: "core/b", Imports: []string{"core/a", "core/f", "core/c"}},
		{Path: "core/c", Imports: []string{"core/b", "core/d"}},
		{Path: "core/e/sub", Imports: []string{"core/e", "core/c"}},
	}
	got := []string{}
	for _, e := range layerViolations(pkgs, layers) {
		got = append(got, e.Kind+" "+e.Key())
	}
	want := []string{"upward core/b -> core/c", "sideways core/c -> core/d"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("layerViolations = %v, want %v", got, want)
	}
}
