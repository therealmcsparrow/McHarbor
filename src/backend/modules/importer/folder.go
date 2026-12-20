// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// composeCandidates are the base compose names, in the order Dockge and compose pick them.
var composeCandidates = []string{"compose.yaml", "docker-compose.yaml", "docker-compose.yml", "compose.yml"}

// overrideCandidates are the override files compose and Arcane read beside the base file.
var overrideCandidates = []string{"compose.override.yaml", "compose.override.yml", "docker-compose.override.yaml", "docker-compose.override.yml"}

// sharedEnvNames are the env files a tool keeps at the root of its stacks folder and passes to
// every stack: Dockge's global.env (only on Dockge's unreleased master, not 1.5.0), and Arcane's
// .env.global. In both the stack's own .env wins (Arcane backend/pkg/projects/env.go, v3.4.1).
var sharedEnvNames = map[string]string{SourceDockge: "global.env", SourceArcane: ".env.global"}

// listedNames is the filename allow-list a folder listing returns; nothing else is ever read,
// apart from a file a stack's own COMPOSE_FILE names.
func listedNames() []string {
	names := append([]string{".env", "global.env", ".env.global"}, composeCandidates...)
	return append(names, overrideCandidates...)
}

// FolderReader lists and reads a stacks folder on a host without extracting anything. Walk lists
// the allow-listed files up to maxDepth below root and hands fn a reader bounded per file.
type FolderReader interface {
	Walk(ctx context.Context, root string, maxDepth int, names []string, fn func(list []string, read func(rel string) ([]byte, error)) error) error
	// Sizes measures folders in KiB; a folder it cannot measure is absent from the answer.
	Sizes(ctx context.Context, paths []string) map[string]int64
}

// refusedRoots are host folders an import never reads, whatever the operator types.
var refusedRoots = []string{"/proc", "/sys", "/dev", "/etc"}

// checkHostPath refuses a host folder that is not absolute, is the root, or lies under a system
// folder. The path is cleaned first, so /opt/../etc is refused as /etc.
func checkHostPath(p string) (string, error) {
	if p == "" || !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\x00\n\r") {
		return "", fmt.Errorf("%w: %q is not an absolute path", ErrPathRefused, p)
	}
	clean := path.Clean(p)
	if clean == "/" {
		return "", fmt.Errorf("%w: the root folder", ErrPathRefused)
	}
	for _, r := range refusedRoots {
		if clean == r || strings.HasPrefix(clean, r+"/") {
			return "", fmt.Errorf("%w: %s", ErrPathRefused, clean)
		}
	}
	return clean, nil
}

// folderOpts says how one stacks folder is laid out.
type folderOpts struct {
	Kind         string
	ProjectDepth int
}

var projectNameUnsafe = regexp.MustCompile(`[^a-z0-9_-]+`)

// composeProjectName is the project name compose derives from a folder name.
func composeProjectName(dir string) string {
	n := projectNameUnsafe.ReplaceAllString(strings.ToLower(path.Base(dir)), "")
	return strings.TrimLeft(n, "_-")
}

// dotenvValue reads one key from .env text the simple way compose does for COMPOSE_FILE.
func dotenvValue(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		return v
	}
	return ""
}

// dotenvKeys returns the keys .env text sets, in order.
func dotenvKeys(text string) []string {
	var keys []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, _, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if ok {
			keys = append(keys, strings.TrimSpace(k))
		}
	}
	return keys
}

// mergeSharedEnv puts the shared file's lines first and the stack's own after, so the stack's
// value wins as it does with two --env-file flags; it returns the keys taken from the shared file.
func mergeSharedEnv(shared, own string) (string, []string) {
	if strings.TrimSpace(shared) == "" {
		return own, nil
	}
	ownKeys := map[string]bool{}
	for _, k := range dotenvKeys(own) {
		ownKeys[k] = true
	}
	var lines, taken []string
	for _, line := range strings.Split(shared, "\n") {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, _, ok := strings.Cut(strings.TrimPrefix(trimmed, "export "), "=")
		k = strings.TrimSpace(k)
		if !ok || ownKeys[k] {
			continue
		}
		lines = append(lines, trimmed)
		taken = append(taken, k)
	}
	if len(lines) == 0 {
		return own, nil
	}
	out := strings.Join(lines, "\n") + "\n"
	if own != "" {
		out += own
	}
	return out, taken
}

// composeFileList splits COMPOSE_FILE into names; only plain relative YAML names inside the
// stack folder are kept, so a .env cannot point the import at another file on the host.
func composeFileList(value, sep string) []string {
	if sep == "" {
		sep = ":"
	}
	var out []string
	for _, n := range strings.Split(value, sep) {
		n = strings.TrimPrefix(strings.TrimSpace(n), "./")
		if !safeRelName(n) || (!strings.HasSuffix(n, ".yml") && !strings.HasSuffix(n, ".yaml")) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// scanFolder reads one stacks folder into items. A project is a folder up to ProjectDepth
// below root that holds a base compose file; every read is capped per file and in total.
func scanFolder(ctx context.Context, fr FolderReader, root string, o folderOpts, budget *int64) ([]StagedItem, error) {
	var items []StagedItem
	err := fr.Walk(ctx, root, o.ProjectDepth+1, listedNames(), func(list []string, read func(string) ([]byte, error)) error {
		readCapped := func(rel string) (string, error) {
			b, err := read(rel)
			if err != nil {
				return "", err
			}
			if len(b) > maxStackFileBytes {
				return "", fmt.Errorf("%w: %s", ErrEntryTooLarge, rel)
			}
			*budget -= int64(len(b))
			if *budget < 0 {
				return "", ErrSourceTooLarge
			}
			return string(b), nil
		}
		files := map[string]map[string]bool{}
		for _, p := range list {
			if !safeRelName(p) {
				continue
			}
			dir, base := path.Dir(p), path.Base(p)
			if files[dir] == nil {
				files[dir] = map[string]bool{}
			}
			files[dir][base] = true
		}
		shared := ""
		if name := sharedEnvNames[o.Kind]; name != "" && files["."][name] {
			s, err := readCapped(name)
			if err != nil {
				return err
			}
			shared = s
		}
		var dirs []string
		for dir, names := range files {
			if dir == "." || strings.Count(dir, "/")+1 > o.ProjectDepth {
				continue
			}
			for _, c := range composeCandidates {
				if names[c] {
					dirs = append(dirs, dir)
					break
				}
			}
		}
		sort.Strings(dirs)
		if len(dirs) > maxStacks {
			return ErrTooManyStacks
		}
		for _, dir := range dirs {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%w: %w", ErrScanTimeout, err)
			}
			item, err := readProject(dir, files[dir], shared, root, o, readCapped)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return nil
	})
	return items, err
}

// readProject reads one project folder: its .env, its base compose file (or the files its
// COMPOSE_FILE names) and any override, merged into the one file McHarbor stores.
func readProject(dir string, names map[string]bool, shared, root string, o folderOpts, read func(string) (string, error)) (StagedItem, error) {
	item := StagedItem{Kind: KindStack, StackType: StackCompose, SourceRef: dir, OriginalDir: path.Join(root, dir)}
	ownEnv := ""
	if names[".env"] {
		s, err := read(dir + "/.env")
		if err != nil {
			return item, err
		}
		ownEnv = s
	}
	var base string
	var overrides []string
	if cf := dotenvValue(ownEnv, "COMPOSE_FILE"); cf != "" {
		list := composeFileList(cf, dotenvValue(ownEnv, "COMPOSE_PATH_SEPARATOR"))
		for i, n := range list {
			text, err := read(dir + "/" + n)
			if err != nil {
				return item, err
			}
			if i == 0 {
				base = text
				continue
			}
			overrides = append(overrides, text)
			item.Overrides = append(item.Overrides, NamedFile{Name: n, Content: text})
		}
		if base != "" {
			item.Notes = append(item.Notes, Finding{Code: "compose_file_env", Severity: SeverityInfo, Detail: strings.Join(list, ", ")})
		}
	}
	if base == "" {
		for _, c := range composeCandidates {
			if names[c] {
				text, err := read(dir + "/" + c)
				if err != nil {
					return item, err
				}
				base = text
				break
			}
		}
		for _, c := range overrideCandidates {
			if names[c] {
				text, err := read(dir + "/" + c)
				if err != nil {
					return item, err
				}
				overrides = append(overrides, text)
				item.Overrides = append(item.Overrides, NamedFile{Name: c, Content: text})
			}
		}
	}
	item.Compose = base
	if len(overrides) > 0 {
		merged, err := mergeCompose(base, overrides)
		if err == nil {
			item.Compose = merged
			item.Notes = append(item.Notes, Finding{Code: "override_merged", Severity: SeverityWarning, Detail: overrideNames(item.Overrides)})
		} else {
			item.Notes = append(item.Notes, Finding{Code: "override_unreadable", Severity: SeverityBlocking, Detail: overrideNames(item.Overrides)})
		}
	}
	item.Env, item.GlobalEnvKeys = mergeSharedEnv(shared, ownEnv)
	if len(item.GlobalEnvKeys) > 0 {
		item.Notes = append(item.Notes, Finding{Code: "shared_env", Severity: SeverityInfo, Detail: sharedEnvNames[o.Kind]})
	}
	item.Name = composeProjectName(dir)
	return item, nil
}

func overrideNames(files []NamedFile) string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	return strings.Join(names, ", ")
}
