// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var sampleVars = TagVars{
	Commit: "abcdef0123456789abcdef0123456789abcdef01",
	Ref:    "feature/login",
	Date:   time.Date(2026, 12, 2, 17, 4, 0, 0, time.UTC),
}

func TestRenderTagFillsEveryPlaceholder(t *testing.T) {
	cases := map[string]string{
		"latest":                   "latest",
		"{{commit}}":               "abcdef0123456789abcdef0123456789abcdef01",
		"sha-{{short_commit}}":     "sha-abcdef0",
		"{{date}}":                 "20261202",
		"{{ref}}":                  "feature-login",
		"{{ref}}-{{short_commit}}": "feature-login-abcdef0",
		"v1.{{ date }}":            "v1.20261202",
	}
	for tmpl, want := range cases {
		got, err := RenderTag(tmpl, sampleVars)
		if err != nil {
			t.Errorf("RenderTag(%q) failed: %v", tmpl, err)
			continue
		}
		if got != want {
			t.Errorf("RenderTag(%q) = %q, want %q", tmpl, got, want)
		}
	}
}

func TestRenderTagRefusesInvalidTemplates(t *testing.T) {
	bad := []string{
		"",
		"{{branch}}",
		"{{commit}",
		"{{commit",
		"commit}}",
		"a}}b{{commit}}",
		"tag with space",
		"tag/slash",
		"tag:colon",
		"$(whoami)",
		"`id`",
		"tag;rm",
		"-leading-dash",
		".leading-dot",
		strings.Repeat("a", 129),
		"{{commit}}{{commit}}{{commit}}{{commit}}",
	}
	for _, tmpl := range bad {
		if _, err := RenderTag(tmpl, sampleVars); !errors.Is(err, ErrInvalidTagTemplate) {
			t.Errorf("RenderTag(%q) = %v, want ErrInvalidTagTemplate", tmpl, err)
		}
	}
}

func TestRenderTagSanitisesUnsafeRefCharacters(t *testing.T) {
	got, err := RenderTag("{{ref}}", TagVars{Ref: "refs/heads/feat/a b;c$(x)"})
	if err != nil {
		t.Fatalf("RenderTag failed: %v", err)
	}
	if got != "feat-a-b-c-x" {
		t.Fatalf("RenderTag = %q, want feat-a-b-c-x", got)
	}
	if _, err := RenderTag("{{ref}}", TagVars{Ref: "///"}); !errors.Is(err, ErrInvalidTagTemplate) {
		t.Fatalf("a ref that sanitises to nothing must fail, got %v", err)
	}
}

func TestRenderTagsPrefixesAndDeduplicates(t *testing.T) {
	refs, err := RenderTags("registry.example.com/team/app", []string{"latest", "{{short_commit}}", "latest"}, sampleVars)
	if err != nil {
		t.Fatalf("RenderTags failed: %v", err)
	}
	want := []string{"registry.example.com/team/app:latest", "registry.example.com/team/app:abcdef0"}
	if strings.Join(refs, ",") != strings.Join(want, ",") {
		t.Fatalf("RenderTags = %v, want %v", refs, want)
	}
}

func TestValidateTagTemplatesBounds(t *testing.T) {
	if err := ValidateTagTemplates(nil); !errors.Is(err, ErrInvalidTagTemplate) {
		t.Fatalf("no templates must fail, got %v", err)
	}
	many := make([]string, maxTagTemplates+1)
	for i := range many {
		many[i] = "t" + strings.Repeat("x", i)
	}
	if err := ValidateTagTemplates(many); !errors.Is(err, ErrInvalidTagTemplate) {
		t.Fatalf("too many templates must fail, got %v", err)
	}
	if err := ValidateTagTemplates([]string{"latest", "{{date}}-{{short_commit}}"}); err != nil {
		t.Fatalf("valid templates refused: %v", err)
	}
}

func TestNormalizeRefusesUnsafeDefinitions(t *testing.T) {
	base := DefinitionInput{
		Name: "app", RepoURL: "https://git.example.com/team/app.git", Repository: "registry.example.com/team/app",
		TagTemplates: []string{"latest"}, BuilderEnvironmentID: "env1",
	}
	if _, err := normalize(base); err != nil {
		t.Fatalf("valid definition refused: %v", err)
	}
	cases := map[string]func(*DefinitionInput){
		"file remote":      func(in *DefinitionInput) { in.RepoURL = "file:///etc" },
		"ssh remote":       func(in *DefinitionInput) { in.RepoURL = "ssh://git@example.com/x.git" },
		"creds in url":     func(in *DefinitionInput) { in.RepoURL = "https://user:pw@example.com/x.git" },
		"context escape":   func(in *DefinitionInput) { in.ContextPath = "../outside" },
		"absolute context": func(in *DefinitionInput) { in.ContextPath = "/etc" },
		"dockerfile up":    func(in *DefinitionInput) { in.DockerfilePath = "../Dockerfile" },
		"plain token":      func(in *DefinitionInput) { in.GitTokenRef = "ghp_plaintext" },
		"two, no push":     func(in *DefinitionInput) { in.Platforms = []string{"linux/amd64", "linux/arm64"}; in.Push = false },
		"nine platforms":   func(in *DefinitionInput) { in.Push = true; in.Platforms = ninePlatforms },
		"reserved arg": func(in *DefinitionInput) {
			in.Push = true
			in.Platforms = twoPlatforms
			in.BuildArgs = map[string]string{"DOCKER_HOST": "x"}
		},
		"bad platform":    func(in *DefinitionInput) { in.Platforms = []string{"linux"} },
		"bad arg name":    func(in *DefinitionInput) { in.BuildArgs = map[string]string{"A-B": "x"} },
		"bad cron":        func(in *DefinitionInput) { in.Schedule = "every day" },
		"enabled no cron": func(in *DefinitionInput) { in.ScheduleEnabled = true },
		"bad repository":  func(in *DefinitionInput) { in.Repository = "Registry/UPPER" },
		"tagged repo":     func(in *DefinitionInput) { in.Repository = "app@sha256:abc" },
		"ref with dotdot": func(in *DefinitionInput) { in.Ref = "main..x" },
		"no builder":      func(in *DefinitionInput) { in.BuilderEnvironmentID = "" },
	}
	for name, mutate := range cases {
		in := base
		mutate(&in)
		if _, err := normalize(in); err == nil {
			t.Errorf("%s: normalize accepted it", name)
		} else if _, ok := codeFor(err); !ok {
			t.Errorf("%s: error %v has no i18n code", name, err)
		}
	}
}

var (
	twoPlatforms  = []string{"linux/amd64", "linux/arm64"}
	ninePlatforms = []string{"linux/amd64", "linux/arm64", "linux/arm/v7", "linux/arm/v6", "linux/386",
		"linux/ppc64le", "linux/s390x", "linux/riscv64", "linux/mips64le"}
)

// TestNormalizeMultiPlatformNeedsPush guards GIT-3: the classic image store cannot hold a
// manifest list, so two platforms are refused without push and accepted with it.
func TestNormalizeMultiPlatformNeedsPush(t *testing.T) {
	in := DefinitionInput{
		Name: "app", RepoURL: "https://git.example.com/team/app.git", Repository: "registry.example.com/team/app",
		TagTemplates: []string{"latest"}, BuilderEnvironmentID: "env1", Platforms: twoPlatforms,
	}
	if _, err := normalize(in); !errors.Is(err, ErrMultiPlatformNeedsPush) {
		t.Fatalf("two platforms without push: got %v, want ErrMultiPlatformNeedsPush", err)
	}
	if code, ok := codeFor(ErrMultiPlatformNeedsPush); !ok || code != ErrBuildMultiPlatformNeedsPush {
		t.Fatalf("ErrMultiPlatformNeedsPush maps to %q", code)
	}
	in.Push = true
	out, err := normalize(in)
	if err != nil {
		t.Fatalf("two platforms with push refused: %v", err)
	}
	if len(out.Platforms) != 2 {
		t.Fatalf("platforms = %v", out.Platforms)
	}
	in.Platforms = []string{"linux/amd64", " linux/amd64 "}
	if out, err = normalize(in); err != nil || len(out.Platforms) != 1 {
		t.Fatalf("a repeated platform must collapse to one, got %v, %v", out.Platforms, err)
	}
}
