// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

func TestDetectRuntimeStoresWhatTheProbeLearned(t *testing.T) {
	database := openDB(t)
	if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES ('e1', 'pod')`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, nil, nil, t.TempDir())
	probe := func(context.Context, string) (docker.RuntimeInfo, error) {
		return docker.RuntimeInfo{Runtime: docker.RuntimePodman, Version: "5.4.1", Rootless: true}, nil
	}
	if err := svc.DetectRuntime(context.Background(), "e1", probe); err != nil {
		t.Fatal(err)
	}
	var rt, ver string
	var rootless int
	if err := database.QueryRow(`SELECT runtime, runtime_rootless, runtime_version FROM environments WHERE id = 'e1'`).Scan(&rt, &rootless, &ver); err != nil {
		t.Fatal(err)
	}
	if rt != "podman" || rootless != 1 || ver != "5.4.1" {
		t.Fatalf("stored %q rootless=%d version=%q", rt, rootless, ver)
	}
}

func TestDetectRuntimeKeepsTheStoredValueWhenTheProbeFails(t *testing.T) {
	database := openDB(t)
	if _, err := database.Exec(`INSERT INTO environments (id, name, runtime) VALUES ('e1', 'pod', 'podman')`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, nil, nil, t.TempDir())
	boom := errors.New("agent unreachable")
	err := svc.DetectRuntime(context.Background(), "e1", func(context.Context, string) (docker.RuntimeInfo, error) {
		return docker.RuntimeInfo{}, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	var rt string
	if err := database.QueryRow(`SELECT runtime FROM environments WHERE id = 'e1'`).Scan(&rt); err != nil || rt != "podman" {
		t.Fatalf("runtime = %q err=%v", rt, err)
	}
}
