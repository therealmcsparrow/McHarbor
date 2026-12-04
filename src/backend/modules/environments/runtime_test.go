// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func TestApplyRuntimeDefaultsToDockerWithFullCapabilities(t *testing.T) {
	var env Environment
	applyRuntime(&env, runtimeColumns{})
	if env.Runtime != "docker" || !env.Capabilities.Swarm || !env.Capabilities.BuildCachePrune {
		t.Fatalf("docker env changed: %+v", env)
	}
}

func TestApplyRuntimePodmanDisablesIncompatibleFeatures(t *testing.T) {
	var env Environment
	applyRuntime(&env, runtimeColumns{runtime: "podman", rootless: true, version: "5.2.2"})
	if env.Runtime != "podman" || !env.RuntimeRootless || env.RuntimeVersion != "5.2.2" {
		t.Fatalf("runtime fields: %+v", env)
	}
	if env.Capabilities.Swarm || env.Capabilities.BuildCachePrune {
		t.Fatalf("capabilities not reduced: %+v", env.Capabilities)
	}
}

func TestApplyRuntimeChoiceSetsClearsAndIgnores(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "rt.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('e1', 'pod')`); err != nil {
		t.Fatal(err)
	}
	svc := &Service{db: database}
	ctx := context.Background()
	stored := func() string {
		var rt string
		if err := database.QueryRow(`SELECT runtime FROM environments WHERE id = 'e1'`).Scan(&rt); err != nil {
			t.Fatal(err)
		}
		return rt
	}
	for _, c := range []struct{ in, want string }{
		{"podman", "podman"}, {"", "podman"}, {"bogus", "podman"}, {"auto", ""}, {"docker", "docker"},
	} {
		if err := svc.applyRuntimeChoice(ctx, "e1", c.in); err != nil {
			t.Fatal(err)
		}
		if got := stored(); got != c.want {
			t.Fatalf("after %q runtime = %q, want %q", c.in, got, c.want)
		}
	}
}
