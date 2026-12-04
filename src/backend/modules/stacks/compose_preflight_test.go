// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

func preflightService(t *testing.T, runtime string) *Service {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "pf.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if _, err := database.Exec(`CREATE TABLE environments (id TEXT PRIMARY KEY, runtime TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO environments (id, runtime) VALUES ('e1', ?)`, runtime); err != nil {
		t.Fatal(err)
	}
	return &Service{db: database}
}

func stubComposeCLI(t *testing.T, err error) {
	t.Helper()
	old := composeCLIAvailable
	composeCLIAvailable = func(context.Context) error { return err }
	t.Cleanup(func() { composeCLIAvailable = old })
}

func TestPodmanEnvironmentWithoutComposeCLIIsRefusedWithAnActionableCode(t *testing.T) {
	stubComposeCLI(t, errors.New("not found"))
	got := preflightService(t, "podman").composePreflightRefusal(context.Background(), "e1")
	if got != ErrStackComposeCLIMissing {
		t.Fatalf("code = %q", got)
	}
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		msg := i18n.T(lang, got)
		if msg == "" || msg == string(got) {
			t.Fatalf("%s has no translation of %s", lang, got)
		}
	}
}

func TestPodmanEnvironmentWithComposeCLIAndDockerEnvironmentsPass(t *testing.T) {
	stubComposeCLI(t, nil)
	if got := preflightService(t, "podman").composePreflightRefusal(context.Background(), "e1"); got != "" {
		t.Fatalf("podman with CLI refused: %q", got)
	}
	stubComposeCLI(t, errors.New("not found"))
	if got := preflightService(t, "docker").composePreflightRefusal(context.Background(), "e1"); got != "" {
		t.Fatalf("docker environment must not be preflighted: %q", got)
	}
	if got := preflightService(t, "").composePreflightRefusal(context.Background(), "e1"); got != "" {
		t.Fatalf("unset runtime must read as docker: %q", got)
	}
}

func stubAgentCompose(t *testing.T, isAgent, has, known bool) {
	t.Helper()
	old := agentComposeCapability
	agentComposeCapability = func(context.Context, *Service, string) (bool, bool, bool) { return isAgent, has, known }
	t.Cleanup(func() { agentComposeCapability = old })
}

func TestAgentEnvironmentRefusesOnlyWhenTheAgentReportsNoComposeCLI(t *testing.T) {
	stubComposeCLI(t, nil)
	cases := []struct {
		name       string
		isAgent    bool
		has, known bool
		want       i18n.MsgCode
	}{
		{"known and absent", true, false, true, ErrStackAgentComposeCLIMissing},
		{"known and present", true, true, true, ""},
		{"unknown (older agent)", true, false, false, ""},
		{"not an agent environment", false, false, true, ""},
	}
	for _, runtime := range []string{"docker", "podman", ""} {
		for _, tc := range cases {
			stubAgentCompose(t, tc.isAgent, tc.has, tc.known)
			got := preflightService(t, runtime).composePreflightRefusal(context.Background(), "e1")
			if got != tc.want {
				t.Errorf("runtime %q, %s: code = %q, want %q", runtime, tc.name, got, tc.want)
			}
		}
	}
}

func TestAgentPodmanEnvironmentIsNotCheckedForTheLocalCLI(t *testing.T) {
	stubComposeCLI(t, errors.New("not found"))
	stubAgentCompose(t, true, true, true)
	if got := preflightService(t, "podman").composePreflightRefusal(context.Background(), "e1"); got != "" {
		t.Fatalf("an agent runs compose on its own host, got %q", got)
	}
}

func TestAgentComposeCLIMissingNamesTheRequirementInSixLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.EN, i18n.NL, i18n.DE, i18n.ES, i18n.FR, i18n.PT} {
		msg := i18n.T(lang, ErrStackAgentComposeCLIMissing)
		if msg == "" || msg == string(ErrStackAgentComposeCLIMissing) {
			t.Fatalf("%s has no translation", lang)
		}
		if !strings.Contains(msg, "docker compose") {
			t.Fatalf("%s message does not name the requirement: %q", lang, msg)
		}
	}
}

// TestRunDockerComposeRefusesThroughThePreflight: the preflight must sit on the one path
// every compose operation takes, ahead of both the agent and the local branch; a run on a
// Podman host with no compose CLI returns the actionable refusal and goes no further.
func TestRunDockerComposeRefusesThroughThePreflight(t *testing.T) {
	stubComposeCLI(t, errors.New("not found"))
	stubAgentCompose(t, false, false, false)
	ctx := context.Background()
	var res *ComposeResult
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("runDockerCompose went past the preflight: %v", r)
			}
		}()
		res = preflightService(t, "podman").runDockerCompose(ctx, []string{"config"}, t.TempDir(), nil, "e1")
	}()
	want := i18n.T(i18n.FromContext(ctx), ErrStackComposeCLIMissing)
	if res == nil || res.Success || res.Error != want {
		t.Fatalf("result = %+v, want the refusal %q", res, want)
	}
}
