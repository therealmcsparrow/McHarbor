// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
)

// TestParticipantRewritesOnlyBindsUnderTheOldPrefix is § 8.1 step 4 for containers: the
// recreate's mount list moves each bind under the old root and keeps a sibling prefix, a named
// volume, tmpfs and its options as they were; the secret-files mount is left to recreate.
func TestParticipantRewritesOnlyBindsUnderTheOldPrefix(t *testing.T) {
	info := container.InspectResponse{
		Config: &container.Config{Image: "app", Labels: map[string]string{dataRootLabel: "/srv/data", dataRootNameLabel: "app", "keep": "me"}},
		HostConfig: &container.HostConfig{
			Binds: []string{"/srv/data/app/conf:/conf:ro", "/srv/data2/x:/x", "/srv/data:/all:rslave", "named:/named"},
			Tmpfs: map[string]string{"/run": "size=64m"},
		},
		Mounts: []container.MountPoint{
			{Type: mount.TypeBind, Source: "/srv/data/app/conf", Destination: "/conf", RW: false, Propagation: mount.PropagationRPrivate},
			{Type: mount.TypeBind, Source: "/srv/data2/x", Destination: "/x", RW: true, Propagation: mount.PropagationRPrivate},
			{Type: mount.TypeBind, Source: "/srv/data", Destination: "/all", RW: true, Propagation: mount.PropagationRSlave},
			{Type: mount.TypeVolume, Name: "named", Source: "/var/lib/docker/volumes/named/_data", Destination: "/named", RW: true},
			{Type: mount.TypeVolume, Name: "mcharbor-secrets-app", Destination: secrets.SecretMountPath},
		},
	}
	edits, changed, err := repointMounts(info, "/srv/data", "/mnt/new")
	if err != nil || !changed {
		t.Fatalf("repointMounts: changed=%v err=%v", changed, err)
	}
	want := []MountEdit{
		{Type: "bind", Source: "/mnt/new/app/conf", Target: "/conf", ReadOnly: true, Propagation: "rprivate"},
		{Type: "bind", Source: "/srv/data2/x", Target: "/x", Propagation: "rprivate"},
		{Type: "bind", Source: "/mnt/new", Target: "/all", Propagation: "rslave"},
		{Type: "volume", Source: "named", Target: "/named"},
		{Type: "tmpfs", Target: "/run"},
	}
	if !reflect.DeepEqual(edits, want) {
		t.Fatalf("edits = %+v\nwant %+v", edits, want)
	}
	if err := validateMountEdits(edits); err != nil {
		t.Fatalf("the edit list would be refused by recreate: %v", err)
	}

	labels := repointLabels(info.Config.Labels, "/srv/data", "/mnt/new")
	wantLabels := map[string]string{dataRootLabel: "/mnt/new", dataRootNameLabel: "app", "keep": "me"}
	if !maps.Equal(labels, wantLabels) || info.Config.Labels[dataRootLabel] != "/srv/data" {
		t.Fatalf("labels = %v (original %v), want %v", labels, info.Config.Labels, wantLabels)
	}
	if got := repointLabels(map[string]string{dataRootLabel: "/srv/data2"}, "/srv/data", "/mnt/new"); got[dataRootLabel] != "/srv/data2" {
		t.Fatalf("a sibling root label moved: %v", got)
	}

	info.HostConfig.Binds = []string{"/srv/data/app:/a:z"}
	if _, _, err := repointMounts(info, "/srv/data", "/mnt/new"); !errors.Is(err, errBindOptionsLost) {
		t.Fatalf("a bind option the edit list cannot carry was not refused: %v", err)
	}
}

// TestParticipantExcludesComposeLabelledContainers: a McHarbor stack's containers belong to
// the stacks participant and are not listed here; another compose project's are listed as not
// movable, because recreating one outside compose would break the project.
func TestParticipantExcludesComposeLabelledContainers(t *testing.T) {
	f := newSPFixture(t)
	if _, err := f.db.Exec(`INSERT INTO stacks (id, name, environment_id, project_path, compose_file, status, created_at, updated_at)
		VALUES ('st1', 'Shop', 'envB', '/srv/data/shop', 'docker-compose.yml', 'unknown', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	doc := func(id, name, labels, source string) string {
		return `{"Id":"` + id + `","Name":"/` + name + `","State":{"Status":"running","Running":true},` +
			`"Config":{"Image":"alpine","Labels":{` + labels + `}},"HostConfig":{},"NetworkSettings":{"Networks":{}},` +
			`"Mounts":[{"Type":"bind","Source":"` + source + `","Destination":"/d","RW":true}]}`
	}
	f.other.docs = map[string]string{
		"solo":    doc("a1a1a1a1a1a10000000000000000000000000000000000000000000000000001", "solo", "", "/srv/data/solo"),
		"shop":    doc("a2a2a2a2a2a20000000000000000000000000000000000000000000000000002", "shop-web-1", `"com.docker.compose.project":"shop"`, "/srv/data/shop/html"),
		"foreign": doc("a3a3a3a3a3a30000000000000000000000000000000000000000000000000003", "ext-db-1", `"com.docker.compose.project":"ext"`, "/srv/data/ext"),
		"vol": `{"Id":"a5a5a5a5a5a50000000000000000000000000000000000000000000000000005","Name":"/vol","State":{"Status":"running","Running":true},` +
			`"Config":{"Image":"alpine","Labels":{}},"HostConfig":{},"NetworkSettings":{"Networks":{}},` +
			`"Mounts":[{"Type":"volume","Name":"vdata","Source":"/srv/data/vol","Destination":"/v","RW":true}]}`,
		"sibling": doc("a4a4a4a4a4a40000000000000000000000000000000000000000000000000004", "sib", "", "/srv/data2/sib"),
	}

	got, err := NewDataRootParticipant(f.h.svc).List(context.Background(), "envB", "/srv/data")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	slices.SortFunc(got, func(a, b dr.Workload) int { return strings.Compare(a.Name, b.Name) })
	want := []dr.Workload{
		{Kind: "container", Ref: "ext-db-1", Name: "ext-db-1", Paths: []string{"/srv/data/ext"}, Movable: false, Reason: ReasonComposeProject},
		{Kind: "container", Ref: "solo", Name: "solo", Paths: []string{"/srv/data/solo"}, Movable: true},
		{Kind: "container", Ref: "vol", Name: "vol", Paths: []string{"/srv/data/vol"}, Movable: false, Reason: ReasonNamedVolume},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("List = %+v\nwant %+v", got, want)
	}
}

// TestParticipantRepointStillRefusesASocketBind is F2/B2 for the move: the host-access check
// reads the final recreate spec on McHarbor's own environment, so a container that also binds
// the docker socket is not recreated by a move nobody attached a host_self.manage decision to.
func TestParticipantRepointStillRefusesASocketBind(t *testing.T) {
	f := newSPFixture(t)
	f.self.docs["sockdata"] = `{"Id":"b1b1b1b1b1b10000000000000000000000000000000000000000000000000001","Name":"/sockdata",` +
		`"State":{"Status":"exited"},"Config":{"Image":"portainer/agent","Env":[],"Labels":{}},` +
		`"HostConfig":{"Binds":["/var/run/docker.sock:/var/run/docker.sock","/srv/data/app:/data"]},"NetworkSettings":{"Networks":{}},` +
		`"Mounts":[{"Type":"bind","Source":"/var/run/docker.sock","Destination":"/var/run/docker.sock","RW":true},` +
		`{"Type":"bind","Source":"/srv/data/app","Destination":"/data","RW":true}]}`
	p := NewDataRootParticipant(f.h.svc)
	w := dr.Workload{Kind: "container", Ref: "sockdata", Name: "sockdata"}
	for name, ctx := range map[string]context.Context{
		"no decision":     context.Background(),
		"denied decision": selfguard.WithDecision(context.Background(), false),
	} {
		err := p.Repoint(ctx, "envA", w, "/srv/data", "/mnt/new")
		var ref *selfguard.Refusal
		if !errors.As(err, &ref) {
			t.Fatalf("%s: Repoint error = %v, want a host_self refusal", name, err)
		}
	}
	for _, call := range []string{"stop:sockdata", "create::"} {
		if f.self.called(call) {
			t.Fatalf("a refused repoint still reached the daemon: %v", f.self.calls)
		}
	}
}
