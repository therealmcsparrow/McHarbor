// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/therealmcsparrow/mcharbor/core/composegen"
)

type fakeEngine struct {
	inspect map[string]container.InspectResponse
	calls   []string
}

func (f *fakeEngine) Inspect(_ context.Context, _, id string) (container.InspectResponse, error) {
	info, ok := f.inspect[id]
	if !ok {
		return container.InspectResponse{}, errors.New("no such container")
	}
	return info, nil
}
func (f *fakeEngine) ImageDefaults(context.Context, string, string) *composegen.ImageDefaults {
	return nil
}
func (f *fakeEngine) Rename(_ context.Context, _, id, name string) error {
	f.calls = append(f.calls, "rename "+id+" "+name)
	return nil
}
func (f *fakeEngine) Stop(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "stop "+id)
	return nil
}
func (f *fakeEngine) Start(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "start "+id)
	return nil
}
func (f *fakeEngine) Remove(_ context.Context, _, id string) error {
	f.calls = append(f.calls, "remove "+id)
	return nil
}

type fakeStacks struct {
	engine    *fakeEngine
	created   []StackCreate
	upErr     error
	discarded []string
}

func (f *fakeStacks) Create(_ context.Context, req StackCreate) error {
	f.created = append(f.created, req)
	return nil
}
func (f *fakeStacks) Up(context.Context, string) error {
	f.engine.calls = append(f.engine.calls, "up")
	return f.upErr
}
func (f *fakeStacks) Discard(_ context.Context, name string) error {
	f.engine.calls = append(f.engine.calls, "discard")
	f.discarded = append(f.discarded, name)
	return nil
}

func ctr(id, name string, running bool, env ...string) container.InspectResponse {
	return container.InspectResponse{
		ID: id, Name: "/" + name, State: &container.State{Running: running},
		Config:          &container.Config{Image: "img:1", Env: env, Labels: map[string]string{}},
		HostConfig:      &container.HostConfig{PortBindings: network.PortMap{}, NetworkMode: "bridge"},
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{"bridge": {}}},
	}
}

func fixture() (*Service, *fakeEngine, *fakeStacks) {
	eng := &fakeEngine{inspect: map[string]container.InspectResponse{
		"id-web1234567":  ctr("id-web1234567", "web", true, "DB_PASSWORD=hunter2hunter2", "MODE=prod"),
		"id-db123456789": ctr("id-db123456789", "db", false),
		"id-mcharbor12":  ctr("id-mcharbor12", "mcharbor", true, "MCHARBOR_SECRET=x"),
	}}
	st := &fakeStacks{engine: eng}
	return NewService(eng, st, nil), eng, st
}

func TestPreviewMasksVariablesAndRefusesSelf(t *testing.T) {
	svc, _, _ := fixture()
	p, err := svc.Preview(context.Background(), "env", []string{"id-web1234567", "id-db123456789"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.YAML, "hunter2hunter2") || p.MaskedVariables["DB_PASSWORD"] != "••••••••" {
		t.Fatalf("preview leaked or did not mask: %v\n%s", p.MaskedVariables, p.YAML)
	}
	if _, err := svc.Preview(context.Background(), "env", []string{"id-mcharbor12"}); !errors.Is(err, ErrSelf) {
		t.Fatalf("a McHarbor container must be refused, got %v", err)
	}
	if _, err := svc.Preview(context.Background(), "env", nil); !errors.Is(err, ErrNoContainers) {
		t.Fatalf("got %v", err)
	}
}

func TestAdoptDryRunOnlySavesTheStack(t *testing.T) {
	svc, eng, st := fixture()
	res, err := svc.Adopt(context.Background(), "env", AdoptRequest{ContainerIDs: []string{"id-web1234567"}, StackName: "app", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(eng.calls) != 0 || len(st.created) != 1 || !res.DryRun {
		t.Fatalf("a dry run must not touch containers: calls=%v created=%d", eng.calls, len(st.created))
	}
	if st.created[0].EnvVars["DB_PASSWORD"] != "hunter2hunter2" || strings.Contains(st.created[0].Compose, "hunter2") {
		t.Fatalf("the real value belongs in the stack environment, not the file: %+v", st.created[0])
	}
}

func TestAdoptParksOriginalsThenRemovesThemAfterStart(t *testing.T) {
	svc, eng, _ := fixture()
	if _, err := svc.Adopt(context.Background(), "env", AdoptRequest{ContainerIDs: []string{"id-web1234567", "id-db123456789"}, StackName: "app"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(eng.calls, "|")
	want := "rename id-web1234567 web-precompose-id-web|stop id-web1234567|rename id-db123456789 db-precompose-id-db1|up|remove id-web1234567|remove id-db123456789"
	if got != want {
		t.Fatalf("order\n got %s\nwant %s", got, want)
	}
}

func TestAdoptRestoresTheOriginalsWhenTheStackFailsToStart(t *testing.T) {
	svc, eng, st := fixture()
	st.upErr = errors.New("port is already allocated")
	_, err := svc.Adopt(context.Background(), "env", AdoptRequest{ContainerIDs: []string{"id-web1234567"}, StackName: "app"})
	if !errors.Is(err, ErrRecreate) || !strings.Contains(err.Error(), "port is already allocated") {
		t.Fatalf("got %v", err)
	}
	got := strings.Join(eng.calls, "|")
	want := "rename id-web1234567 web-precompose-id-web|stop id-web1234567|up|discard|rename id-web1234567 web|start id-web1234567"
	if got != want {
		t.Fatalf("rollback order\n got %s\nwant %s", got, want)
	}
}

func TestAdoptRefusesAContainerAlreadyInAProject(t *testing.T) {
	svc, eng, st := fixture()
	c := eng.inspect["id-db123456789"]
	c.Config.Labels["com.docker.compose.project"] = "other"
	eng.inspect["id-db123456789"] = c
	_, err := svc.Adopt(context.Background(), "env", AdoptRequest{ContainerIDs: []string{"id-db123456789"}, StackName: "app"})
	if !errors.Is(err, ErrInProject) || len(st.created) != 0 {
		t.Fatalf("got %v, created %d", err, len(st.created))
	}
}
