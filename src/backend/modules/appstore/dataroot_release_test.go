// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"
	"errors"
	"slices"
	"testing"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// fakeInstaller is the stacks contract with a create that can fail.
type fakeInstaller struct {
	createErr error
	removed   []string
}

func (f *fakeInstaller) CreateInstalledStack(_ context.Context, in stacksc.AppInstallInput) (*stacksc.AppInstallOutput, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &stacksc.AppInstallOutput{ID: "stack-1", Name: in.Name}, nil
}

func (f *fakeInstaller) RemoveInstalledStack(_ context.Context, _, name string) error {
	f.removed = append(f.removed, name)
	return nil
}

func (f *fakeInstaller) RemoveInstalledStackWithProgress(ctx context.Context, envID, name string, _ stacksc.AppRemovalProgress) error {
	return f.RemoveInstalledStack(ctx, envID, name)
}

func drain(events <-chan InstallEvent) (last InstallEvent) {
	for e := range events {
		last = e
	}
	return last
}

// TestFailedInstallReleasesTheClaimedFolder keeps a stack create that fails after planInstall
// from holding <root>/<stack>, so a retry under the same name is not refused.
func TestFailedInstallReleasesTheClaimedFolder(t *testing.T) {
	db := openAppStoreTestDB(t)
	createAppStoreTestTables(t, db)
	seedAppStoreCatalog(t, db, "app-1", "whoami", "Whoami")
	inst := &fakeInstaller{createErr: errors.New("compose up failed")}
	svc := NewService(db, inst, nil, newRootedService().logger)
	res := &fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}}
	svc.SetDataRoot(res)

	events := make(chan InstallEvent, 64)
	go svc.InstallWithProgress(context.Background(), InstallRequest{Slug: "whoami", Name: "My App", EnvironmentID: "env1"}, events)
	if last := drain(events); last.Status != "error" {
		t.Fatalf("install should have failed, last event %+v", last)
	}
	if len(res.allocs) != 1 || !slices.Equal(res.released, []string{"stack/my-app"}) {
		t.Fatalf("allocs %+v released %v; want the claim released", res.allocs, res.released)
	}
}

// TestUninstallReleasesTheStackFolder frees the installed stack's folder name once it is gone.
func TestUninstallReleasesTheStackFolder(t *testing.T) {
	db := openAppStoreTestDB(t)
	createAppStoreTestTables(t, db)
	seedAppInstallation(t, db, "install-1", "whoami", "stack-1", "My App", "env-1", "2026-03-17T08:00:00Z")
	inst := &fakeInstaller{}
	svc := NewService(db, inst, nil, newRootedService().logger)
	res := &fakeRoot{root: dr.Root{Path: "/srv/r", Set: true}}
	svc.SetDataRoot(res)

	if _, err := svc.uninstall(context.Background(), "install-1", nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(inst.removed, []string{"My App"}) || !slices.Equal(res.released, []string{"stack/my-app"}) {
		t.Fatalf("removed %v released %v", inst.removed, res.released)
	}
}
