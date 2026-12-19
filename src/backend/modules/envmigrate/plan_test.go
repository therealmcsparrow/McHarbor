// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func TestPlanACleanStackHasNoBlockingFinding(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data", "8080/tcp")
	f := newFixture(t, w)
	m := f.plan(t, PlanRequest{})
	if m.Plan.Blocking() {
		t.Fatalf("a clean plan blocks: %+v", m.Plan.Findings)
	}
	if len(m.Plan.Stacks) != 1 || m.Plan.Stacks[0].Bytes != 300 || m.Plan.Stacks[0].Files != 3 {
		t.Fatalf("plan stacks = %+v; want web measured at 3 files, 300 bytes", m.Plan.Stacks)
	}
	if m.Status != StatusPlanned || len(m.Items) != 1 || m.Items[0].Kind != KindStack {
		t.Fatalf("planned migration = %+v", m)
	}
}

func TestPlanFindingsOnTheTarget(t *testing.T) {
	cases := map[string]struct {
		setup    func(w *world)
		code     string
		severity string
	}{
		"stack name exists": {func(w *world) {
			w.extra["dst"] = append(w.extra["dst"], ContainerInfo{ID: "x", Name: "other", Project: "web"})
		}, FindingStackExists, SeverityBlocking},
		"port clash": {func(w *world) {
			w.extra["dst"] = append(w.extra["dst"], ContainerInfo{ID: "x", Name: "proxy", Running: true, Ports: []string{"8080/tcp"}})
		}, FindingPortClash, SeverityBlocking},
		"non-empty volume": {func(w *world) {
			w.volumes["dst"]["web_data"] = &fakeVol{files: 1, bytes: 1, labels: map[string]string{}}
		}, FindingVolumeNotEmpty, SeverityBlocking},
		"missing external network": {func(w *world) {
			w.stacks["web"].services[0].Networks = []string{"shared"}
			w.networks["src"]["shared"] = ""
		}, FindingNetworkMissing, SeverityBlocking},
		"different architecture": {func(w *world) { w.arch["dst"] = "arm64" }, FindingArchDiffers, SeverityWarning},
		"local-only image of another architecture": {func(w *world) {
			w.arch["dst"] = "arm64"
			w.images["src"]["nginx:1"] = ImageInfo{Ref: "nginx:1", Present: true, LocalOnly: true, Arch: "amd64"}
		}, FindingImageWrongArch, SeverityBlocking},
		"older agent": {func(w *world) { w.route = containersc.RouteDockerCopy }, FindingSlowCopy, SeverityWarning},
		"container name clash": {func(w *world) {
			w.extra["dst"] = append(w.extra["dst"], ContainerInfo{ID: "x", Name: "web-app-1"})
		}, FindingContainerName, SeverityBlocking},
		"stack permission missing at the target": {func(w *world) { w.deny["dst|stacks.manage"] = true }, FindingForbidden, SeverityBlocking},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.addStack("web", "web_data", "8080/tcp")
			tc.setup(w)
			m := newFixture(t, w).plan(t, PlanRequest{})
			if got := codes(m.Plan)[tc.code]; got != tc.severity {
				t.Fatalf("finding %s = %q; want %q (findings %+v)", tc.code, got, tc.severity, m.Plan.Findings)
			}
		})
	}
}

func TestPlanDataRootFolders(t *testing.T) {
	bind := func(w *world, p string) {
		w.stacks["web"].services[0].Mounts = append(w.stacks["web"].services[0].Mounts, MountInfo{Type: "bind", Source: p})
		w.folders["src"][p] = &fakeVol{files: 2, bytes: 20}
	}
	t.Run("target data root unset", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		bind(w, "/srv/data/web")
		f := newFixture(t, w, func(d *Deps) { d.DataRoot = rootResolver{"src": "/srv/data"} })
		if got := codes(f.plan(t, PlanRequest{}).Plan)[FindingDataRootUnset]; got != SeverityBlocking {
			t.Fatalf("data_root_unset = %q; want blocking", got)
		}
	})
	t.Run("folder outside the root is copied only when ticked", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		bind(w, "/opt/web")
		f := newFixture(t, w)
		m := f.plan(t, PlanRequest{})
		if codes(m.Plan)[FindingFolderNotSelected] != SeverityWarning || m.Plan.Folders[0].Selected {
			t.Fatalf("an unticked folder must be listed, not selected: %+v %+v", m.Plan.Folders, m.Plan.Findings)
		}
		m = f.plan(t, PlanRequest{Folders: []string{"/opt/web"}})
		if !m.Plan.Folders[0].Selected || m.Plan.Stacks[0].Bytes != 20 {
			t.Fatalf("a ticked folder must be selected and measured: %+v", m.Plan.Folders)
		}
	})
	t.Run("a top-level link into a system path is refused, one elsewhere is not", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		bind(w, "/data/conf")
		bind(w, "/home/app")
		w.topLinks["src"]["/data"] = "/etc"
		w.topLinks["src"]["/home"] = "/var/home"
		f := newFixture(t, w)
		m := f.plan(t, PlanRequest{Folders: []string{"/data/conf", "/home/app"}})
		refused := map[string]bool{}
		for _, pf := range m.Plan.Folders {
			refused[pf.Path] = pf.Refused
		}
		if !refused["/data/conf"] || refused["/home/app"] {
			t.Fatalf("refused = %v; want /data/conf (-> /etc) refused and /home/app (-> /var/home) kept", refused)
		}
	})
	t.Run("a link chain is followed hop by hop, on both hosts", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		bind(w, "/data/conf")
		bind(w, "/srv/app")
		bind(w, "/loop/x")
		// The chain passes through /run and ends in /opt: only an intermediate hop is a system path.
		w.topLinks["src"]["/data"] = "/mnt"
		w.topLinks["src"]["/mnt"] = "/run/x"
		w.topLinks["src"]["/run"] = "/opt"
		w.topLinks["dst"]["/srv"] = "/usr/srv"
		w.topLinks["src"]["/loop"] = "/loop2"
		w.topLinks["src"]["/loop2"] = "/loop"
		f := newFixture(t, w)
		m := f.plan(t, PlanRequest{Folders: []string{"/data/conf", "/srv/app", "/loop/x"}})
		refused := map[string]bool{}
		for _, pf := range m.Plan.Folders {
			refused[pf.Path] = pf.Refused
		}
		if !refused["/data/conf"] || !refused["/srv/app"] || !refused["/loop/x"] {
			t.Fatalf("refused = %v; want the chain into /run, the new host's link into /usr and the loop all refused", refused)
		}
	})
	for _, sys := range []string{"/etc/ssl", "/usr/local/share", "/var/lib/docker/volumes", "/boot/efi", "/root/.ssh", "/var", "/run/user/1000", "/var/run/app"} {
		t.Run("system path "+sys+" is refused", func(t *testing.T) {
			w := newWorld()
			w.addStack("web", "")
			bind(w, sys)
			f := newFixture(t, w)
			m := f.plan(t, PlanRequest{Folders: []string{sys}})
			if !m.Plan.Folders[0].Refused || codes(m.Plan)[FindingFolderRefused] != SeverityBlocking {
				t.Fatalf("ticking %s must be refused: %+v %+v", sys, m.Plan.Folders, m.Plan.Findings)
			}
		})
	}
	t.Run("a symlinked folder is refused", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		bind(w, "/opt/web/data")
		w.symlinks["src"]["/opt/web/data"] = true
		f := newFixture(t, w)
		m := f.plan(t, PlanRequest{Folders: []string{"/opt/web/data"}})
		if !m.Plan.Folders[0].Refused || m.Plan.Folders[0].Selected || codes(m.Plan)[FindingFolderRefused] != SeverityBlocking {
			t.Fatalf("a symlinked folder must be refused: %+v %+v", m.Plan.Folders, m.Plan.Findings)
		}
	})
	t.Run("stacks sharing a copied folder move together", func(t *testing.T) {
		w := newWorld()
		w.addStack("web", "")
		w.addStack("worker", "")
		bind(w, "/opt/shared")
		w.stacks["worker"].services[0].Mounts = []MountInfo{{Type: "bind", Source: "/opt/shared"}}
		f := newFixture(t, w)
		m := f.plan(t, PlanRequest{Folders: []string{"/opt/shared"}})
		if m.Plan.Stacks[0].Group != m.Plan.Stacks[1].Group {
			t.Fatalf("groups = %s, %s; stacks binding one copied folder must stop together", m.Plan.Stacks[0].Group, m.Plan.Stacks[1].Group)
		}
	})
}

func TestLandingsJoinEveryHopWithTheRestOfThePath(t *testing.T) {
	got := landings("/data/conf", []string{"/mnt", "opt", "", "/etc"}, "conf")
	want := []string{"/data/conf", "/mnt/conf", "/opt/conf", "/etc/conf"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("landings = %v; want %v", got, want)
	}
}

func TestPlanWarnsWhenACopyWouldOutlastTheStepLimit(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.volumes["src"]["web_data"].bytes = 100 << 30
	f := newFixture(t, w, func(d *Deps) { d.MaxStepTimeout = time.Hour })
	if got := codes(f.plan(t, PlanRequest{}).Plan)[FindingCopyTimeout]; got != SeverityWarning {
		t.Fatalf("copy_exceeds_timeout = %q; want a warning for 100 GiB at 10 MiB/s against a 1h limit", got)
	}
	if got := f.svc.stepTimeout(100<<30, 0); got != time.Hour {
		t.Fatalf("stepTimeout = %s; want the 1h cap", got)
	}
	if got := f.svc.stepTimeout(1<<30, 1<<20); got < 50*time.Minute {
		t.Fatalf("stepTimeout for 1 GiB at 1 MiB/s = %s; want it to scale with the data", got)
	}
}

func TestPlanFlagsAStandaloneContainerThatMountsTheDockerSocket(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{{ID: "c1", Name: "watchtower", Labels: map[string]string{},
		Mounts: []MountInfo{{Type: "bind", Source: "/var/run/docker.sock", Destination: "/var/run/docker.sock"}}}}
	m := newFixture(t, w).plan(t, PlanRequest{})
	if codes(m.Plan)[FindingDockerSocket] != SeverityWarning {
		t.Fatalf("findings = %+v; want docker_socket", m.Plan.Findings)
	}
}

func TestPlanListsWhatIsNotMoved(t *testing.T) {
	w := newWorld()
	w.extra["src"] = []ContainerInfo{
		{ID: "a", Name: "ingress", Labels: map[string]string{"mcharbor.ingress.managed": "true"}},
		{ID: "b", Name: "swarm-task", Labels: map[string]string{swarmServiceLabel: "x"}},
		{ID: "c", Name: "zigbee", HasDevices: true, Labels: map[string]string{}},
		{ID: "d", Name: "mcharbor", Labels: map[string]string{"com.mcharbor.role": "server"}},
		{ID: "e", Name: "plain", Image: "redis:7", Labels: map[string]string{}},
	}
	m := newFixture(t, w).plan(t, PlanRequest{})
	reasons := map[string]string{}
	for _, n := range m.Plan.NotMoved {
		reasons[n.Name] = n.Reason
	}
	want := map[string]string{"ingress": NotMovedPluginManaged, "swarm-task": NotMovedSwarm, "zigbee": NotMovedDevices, "mcharbor": NotMovedSelf}
	for name, reason := range want {
		if reasons[name] != reason {
			t.Errorf("%s not moved because %q; want %q", name, reasons[name], reason)
		}
	}
	if len(m.Plan.Containers) != 1 || m.Plan.Containers[0].Name != "plain" {
		t.Fatalf("standalone containers = %+v; want only plain", m.Plan.Containers)
	}
}

func TestPlanSecretsAreNamedAndCopiedOnlyWhenEnvironmentScoped(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	w.secretUses = []secrets.StackSecretUse{
		{SecretID: "s1", Name: "SMTP", Scope: secrets.ScopeEnvironment, EnvironmentID: "src", StackID: "stk-web"},
		{SecretID: "s2", Name: "DB", Scope: secrets.ScopeStack, EnvironmentID: "src", StackID: "stk-web"},
		{SecretID: "s3", Name: "G", Scope: secrets.ScopeGlobal, StackID: "stk-web"},
	}
	m := newFixture(t, w).plan(t, PlanRequest{})
	actions := map[string]string{}
	for _, s := range m.Plan.Secrets {
		actions[s.Name] = s.Action
	}
	if actions["SMTP"] != SecretCopy || actions["DB"] != SecretStack || actions["G"] != SecretGlobal {
		t.Fatalf("secret actions = %v", actions)
	}
	if m.Items[0].Kind != KindSecret || m.Items[0].Ref != "s1" {
		t.Fatalf("the secret copy must run first: %+v", m.Items)
	}

	w.deny["dst|secrets.use"] = true
	m = newFixture(t, w).plan(t, PlanRequest{})
	if codes(m.Plan)[FindingForbidden] != SeverityBlocking {
		t.Fatalf("a copy without secrets.use at the target must block: %+v", m.Plan.Findings)
	}
}

func TestPlanWithoutTheContainersModuleSaysCopyingIsUnavailable(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w, func(d *Deps) { d.Copier = nil; d.Mover = nil })
	m := f.plan(t, PlanRequest{})
	if codes(m.Plan)[FindingCopyUnavailable] != SeverityBlocking || m.Plan.CopyAvailable {
		t.Fatalf("no copier must block with copy_unavailable: %+v", m.Plan.Findings)
	}
	if _, err := f.svc.Start(context.Background(), f.admin, m.ID); !errors.Is(err, ErrBlocked) {
		t.Fatalf("Start of a blocked plan = %v; want ErrBlocked", err)
	}
}

func TestPlanNeedsMigrateAtBothEnvironments(t *testing.T) {
	for _, env := range []string{"src", "dst"} {
		w := newWorld()
		w.deny[env+"|environments.migrate"] = true
		f := newFixture(t, w)
		_, err := f.svc.Plan(context.Background(), f.admin, PlanRequest{SourceEnv: "src", TargetEnv: "dst", SkipProbe: true})
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("plan without environments.migrate at %s = %v; want ErrForbidden", env, err)
		}
	}
	w := newWorld()
	f := newFixture(t, w)
	if _, err := f.svc.Plan(context.Background(), f.admin, PlanRequest{SourceEnv: "src", TargetEnv: "src"}); !errors.Is(err, ErrSameEnvironment) {
		t.Fatalf("plan onto itself = %v; want ErrSameEnvironment", err)
	}
}

func TestPlanGroupsStacksThatShareAVolume(t *testing.T) {
	w := newWorld()
	w.addStack("app", "shared")
	w.addStack("worker", "")
	w.stacks["worker"].services[0].Mounts = []MountInfo{{Type: "volume", Name: "shared"}}
	w.addStack("other", "other_data")
	m := newFixture(t, w).plan(t, PlanRequest{})
	groups := map[string]string{}
	for _, st := range m.Plan.Stacks {
		groups[st.Name] = st.Group
	}
	if groups["app"] != groups["worker"] || groups["app"] == groups["other"] {
		t.Fatalf("groups = %v; app and worker share a volume, other does not", groups)
	}
	win := newFixture(t, w).plan(t, PlanRequest{Mode: ModeWindow})
	for _, st := range win.Plan.Stacks {
		if st.Group != ModeWindow {
			t.Fatalf("window mode must put every stack in one group: %+v", win.Plan.Stacks)
		}
	}
}

func TestProbeMeasuresThroughputAndCleansUp(t *testing.T) {
	w := newWorld()
	w.addStack("web", "web_data")
	f := newFixture(t, w)
	m, err := f.svc.Plan(context.Background(), f.admin, PlanRequest{SourceEnv: "src", TargetEnv: "dst"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Plan.ThroughputBps <= 0 || m.Plan.Stacks[0].DowntimeSeconds < 1 {
		t.Fatalf("throughput %d, downtime %d; want both measured", m.Plan.ThroughputBps, m.Plan.Stacks[0].DowntimeSeconds)
	}
	for env, vols := range w.volumes {
		for name := range vols {
			if len(name) > 22 && name[:22] == "mcharbor-migrate-probe" {
				t.Fatalf("probe volume %s left on %s", name, env)
			}
		}
	}
}

// rootResolver is a dataroot.Resolver over a fixed map of committed roots.
type rootResolver map[string]string

func (r rootResolver) Root(_ context.Context, envID string) (dr.Root, error) {
	p, ok := r[envID]
	return dr.Root{Path: p, Set: ok}, nil
}

func (rootResolver) Allocate(context.Context, string, dr.Allocation) (string, error) { return "", nil }

func (rootResolver) Release(context.Context, string, string, string) error { return nil }
