// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"testing"
)

// TestNormalizeBuilderField: an empty builder is a Dockerfile build, the three names are
// accepted, anything else is refused, and a buildpack takes no Dockerfile path or target.
func TestNormalizeBuilderField(t *testing.T) {
	in := validInput()
	got, err := normalize(in)
	if err != nil || got.Builder != BuilderDockerfile {
		t.Fatalf("default builder = %q, %v", got.Builder, err)
	}
	for _, name := range []string{BuilderDockerfile, BuilderRailpack, BuilderNixpacks} {
		in := validInput()
		in.Builder, in.PlanNetwork = " "+name+" ", true
		if got, err := normalize(in); err != nil || got.Builder != name {
			t.Fatalf("%s: got %q, %v", name, got.Builder, err)
		}
	}
	in.Builder = "pack"
	if _, err := normalize(in); !errors.Is(err, ErrInvalidBuilder) {
		t.Fatalf("unknown builder: %v", err)
	}
	if code, ok := codeFor(ErrInvalidBuilder); !ok || code != ErrBuildInvalidBuilder {
		t.Fatalf("code = %q %v", code, ok)
	}

	pack := validInput()
	pack.Builder, pack.DockerfilePath = BuilderNixpacks, "deploy/Old.Dockerfile"
	got, err = normalize(pack)
	if err != nil || got.DockerfilePath != "Dockerfile" {
		t.Fatalf("a buildpack keeps no Dockerfile path: %q, %v", got.DockerfilePath, err)
	}
	pack.Target = "prod"
	if _, err := normalize(pack); !errors.Is(err, ErrInvalidBuilder) {
		t.Fatalf("a buildpack with a target: %v", err)
	}
}

// TestNormalizeRailpackIsSinglePlatform: Railpack builds through the daemon API, which builds
// one platform, so two are refused with their own code; Nixpacks keeps the multi-platform path.
func TestNormalizeRailpackIsSinglePlatform(t *testing.T) {
	in := validInput()
	in.Builder, in.PlanNetwork, in.Platforms = BuilderRailpack, true, []string{"linux/amd64", "linux/arm64"}
	if _, err := normalize(in); !errors.Is(err, ErrBuilderSinglePlatform) {
		t.Fatalf("railpack with two platforms: %v", err)
	}
	if code, ok := codeFor(ErrBuilderSinglePlatform); !ok || code != ErrBuildBuilderSingleArch {
		t.Fatalf("code = %q %v", code, ok)
	}
	in.Platforms = []string{"linux/arm64"}
	if _, err := normalize(in); err != nil {
		t.Fatalf("railpack with one platform: %v", err)
	}
	in.Builder, in.Platforms = BuilderNixpacks, []string{"linux/amd64", "linux/arm64"}
	if _, err := normalize(in); err != nil {
		t.Fatalf("nixpacks with two platforms: %v", err)
	}
}

// TestRailpackNeedsPushAndTheNetworkSwitch: Railpack builds through buildx (which pushes) and its
// planner downloads Mise, so a definition without push or without the planning-network switch is
// refused with its own code; a Dockerfile definition never keeps the switch; and an agent builder
// is refused when saving, before any run.
func TestRailpackNeedsPushAndTheNetworkSwitch(t *testing.T) {
	in := validInput()
	in.Builder, in.PlanNetwork, in.Push = BuilderRailpack, true, false
	if _, err := normalize(in); !errors.Is(err, ErrRailpackNeedsPush) {
		t.Fatalf("no push: %v", err)
	}
	if code, ok := codeFor(ErrRailpackNeedsPush); !ok || code != ErrBuildRailpackNeedsPush {
		t.Fatalf("code = %q %v", code, ok)
	}
	in.Push, in.PlanNetwork = true, false
	if _, err := normalize(in); !errors.Is(err, ErrPlanNetworkRequired) {
		t.Fatalf("no network switch: %v", err)
	}
	if code, ok := codeFor(ErrPlanNetworkRequired); !ok || code != ErrBuildPlanNetworkRequired {
		t.Fatalf("code = %q %v", code, ok)
	}
	plain := validInput()
	plain.PlanNetwork = true
	if got, err := normalize(plain); err != nil || got.PlanNetwork {
		t.Fatalf("a Dockerfile definition kept the switch: %v %v", got.PlanNetwork, err)
	}
	nix := validInput()
	nix.Builder, nix.PlanNetwork = BuilderNixpacks, false
	if got, err := normalize(nix); err != nil || got.PlanNetwork {
		t.Fatalf("nixpacks plans offline by default: %v %v", got.PlanNetwork, err)
	}

	svc, _ := newTestService(t)
	if _, err := svc.FlagBuilder(context.Background(), "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return oldAgent(), nil }
	in.PlanNetwork = true
	if _, err := svc.Create(context.Background(), in, "u", "admin"); !errors.Is(err, ErrRailpackNeedsNewerAgent) {
		t.Fatalf("old agent builder: %v", err)
	}
	if code, ok := codeFor(ErrRailpackNeedsNewerAgent); !ok || code != ErrBuildRailpackAgentTooOld {
		t.Fatalf("code = %q %v", code, ok)
	}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return fakeAgentTarget{&fakeTarget{}, nil}, nil }
	if _, err := svc.Create(context.Background(), in, "u", "admin"); err != nil {
		t.Fatalf("an agent that accepts the Railpack frontend is refused: %v", err)
	}
}

// TestBuilderRoundTripsAndOldRowsReadAsDockerfile: the column is stored and returned, and a row
// written before migration 172 (no builder in its INSERT) reads back as a Dockerfile build.
func TestBuilderRoundTripsAndOldRowsReadAsDockerfile(t *testing.T) {
	svc, database := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	in := validInput()
	in.Builder, in.PlanNetwork = BuilderRailpack, true
	in.Platforms = []string{"linux/amd64"}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return &fakeTarget{}, nil }
	d, err := svc.Create(ctx, in, "u-admin", "admin")
	if err != nil || d.Builder != BuilderRailpack || !d.PlanNetwork {
		t.Fatalf("create: %+v %v", d, err)
	}
	in.Builder, in.PlanNetwork = BuilderNixpacks, true
	if d, err = svc.Update(ctx, d.ID, in); err != nil || d.Builder != BuilderNixpacks || !d.PlanNetwork {
		t.Fatalf("update: %+v %v", d, err)
	}
	in.PlanNetwork = false
	if d, err = svc.Update(ctx, d.ID, in); err != nil || d.PlanNetwork {
		t.Fatalf("the switch did not turn off: %+v %v", d, err)
	}
	if _, err := database.Exec(`INSERT INTO build_definitions (id, name, repo_url, repository, created_at, updated_at)
		VALUES ('old', 'old', 'https://git.example.com/a.git', 'r/a', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	old, err := svc.Get(ctx, "old")
	if err != nil || old.Builder != BuilderDockerfile {
		t.Fatalf("old row: %+v %v", old, err)
	}
}
