// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"errors"
	"strings"
	"testing"
)

const passwd = "root:x:0:0:root:/root:/bin/sh\nnginx:x:101:101::/nonexistent:/bin/false\n"
const group = "root:x:0:\nnginx:x:101:\nweb:x:2000:\n"

func fileAt(plan InitPlan, path string) (File, bool) {
	for _, f := range plan.Files {
		if f.Path == path {
			return f, true
		}
	}
	return File{}, false
}

func TestPlanInitSystemdDistroImage(t *testing.T) {
	probe := RootProbe{SystemdPath: "/lib/systemd/systemd", HasSbinInit: true, HasShell: true}
	for _, cfg := range []ImageConfig{{}, {Cmd: []string{"/bin/bash"}}, {Cmd: []string{"sh"}}} {
		plan, err := PlanInit(cfg, probe)
		if err != nil {
			t.Fatal(err)
		}
		if plan.InitSystem != InitSystemd || len(plan.InitArgv) != 0 || len(plan.Files) != 0 {
			t.Errorf("%+v: want a plain systemd boot, got %+v", cfg, plan)
		}
	}
	probe.HasSbinInit = false
	plan, err := PlanInit(ImageConfig{}, probe)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.InitArgv) != 1 || plan.InitArgv[0] != "/lib/systemd/systemd" {
		t.Errorf("without /sbin/init the systemd binary is the init, got %v", plan.InitArgv)
	}
}

func TestPlanInitSystemdWithService(t *testing.T) {
	probe := RootProbe{SystemdPath: "/lib/systemd/systemd", HasSbinInit: true, HasShell: true}
	plan, err := PlanInit(ImageConfig{Entrypoint: []string{"/usr/sbin/nginx"}, Cmd: []string{"-g", "daemon off;"}}, probe)
	if err != nil {
		t.Fatal(err)
	}
	if plan.InitSystem != InitSystemd {
		t.Fatalf("init = %s", plan.InitSystem)
	}
	unit, ok := fileAt(plan, "/etc/systemd/system/mcharbor-oci.service")
	if !ok || !strings.Contains(unit.Content, "ExecStart="+WrapperPath) {
		t.Fatalf("missing unit: %+v", plan.Files)
	}
	link, ok := fileAt(plan, "/etc/systemd/system/multi-user.target.wants/mcharbor-oci.service")
	if !ok || link.Target != "../mcharbor-oci.service" {
		t.Fatalf("the unit is not enabled: %+v", link)
	}
	wrapper, ok := fileAt(plan, WrapperPath)
	if !ok || !strings.Contains(wrapper.Content, "set -- '/usr/sbin/nginx' '-g' 'daemon off;'") {
		t.Fatalf("wrapper: %q", wrapper.Content)
	}
}

func TestPlanInitWrapperForAppImage(t *testing.T) {
	cfg := ImageConfig{
		Entrypoint: []string{"/docker-entrypoint.sh"}, Cmd: []string{"it's", "$HOME"},
		Env:        []string{"PATH=/usr/bin:/bin", "MSG=it's \"quoted\"", "1BAD=x"},
		WorkingDir: "/srv/app",
	}
	plan, err := PlanInit(cfg, RootProbe{HasShell: true})
	if err != nil {
		t.Fatal(err)
	}
	if plan.InitSystem != InitNone || len(plan.InitArgv) != 1 || plan.InitArgv[0] != WrapperPath {
		t.Fatalf("plan: %+v", plan)
	}
	script := plan.Files[0].Content
	for _, want := range []string{
		"export PATH='/usr/bin:/bin'\n",
		`export MSG='it'\''s "quoted"'` + "\n",
		"cd '/srv/app' || exit 126\n",
		`set -- '/docker-entrypoint.sh' 'it'\''s' '$HOME'` + "\n",
		"exec \"$@\"\n",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "1BAD") || len(plan.Warnings) != 1 {
		t.Errorf("an invalid variable name must be dropped with a warning: %v\n%s", plan.Warnings, script)
	}
}

func TestPlanInitDropsToImageUser(t *testing.T) {
	plan, err := PlanInit(ImageConfig{Cmd: []string{"/bin/app"}, User: "nginx:web"}, RootProbe{HasShell: true, Passwd: passwd, Group: group})
	if err != nil {
		t.Fatal(err)
	}
	script := plan.Files[0].Content
	if !strings.Contains(script, "exec setpriv --reuid=101 --regid=2000 --clear-groups \"$@\"") {
		t.Errorf("the image user must be applied:\n%s", script)
	}
	if !strings.Contains(script, "exit 126") {
		t.Errorf("a missing setpriv must fail rather than run as root:\n%s", script)
	}
}

func TestPlanInitFallsBackToSuWithoutSetpriv(t *testing.T) {
	plan, err := PlanInit(ImageConfig{Cmd: []string{"/bin/app", "x y"}, User: "nginx"}, RootProbe{HasShell: true, Passwd: passwd, Group: group})
	if err != nil {
		t.Fatal(err)
	}
	script := plan.Files[0].Content
	for _, want := range []string{
		`[ "$u" = 101 ] && [ "$g" = 101 ]`,
		`exec su -s /bin/sh "$name" -c 'exec '\''/bin/app'\'' '\''x y'\'''`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("the su fallback is missing %q:\n%s", want, script)
		}
	}
	if strings.Index(script, "setpriv") > strings.Index(script, "exec su") {
		t.Errorf("setpriv must be tried before su:\n%s", script)
	}
}

func TestPlanInitNoShell(t *testing.T) {
	plan, err := PlanInit(ImageConfig{Entrypoint: []string{"/app/server"}, Env: []string{"A=b"}}, RootProbe{})
	if err != nil {
		t.Fatal(err)
	}
	if plan.InitSystem != InitNone || plan.InitArgv[0] != "/app/server" || len(plan.Files) != 0 || len(plan.Warnings) != 1 {
		t.Errorf("a shell-less image runs its command directly, with a warning: %+v", plan)
	}
	if _, err := PlanInit(ImageConfig{Cmd: []string{"server"}}, RootProbe{}); err == nil {
		t.Error("a relative command with no shell cannot be resolved")
	}
	if _, err := PlanInit(ImageConfig{}, RootProbe{}); !errors.Is(err, ErrNoCommand) {
		t.Errorf("nothing to run: %v", err)
	}
}

func TestPlanInitEmptyCommandFallsBackToShell(t *testing.T) {
	plan, err := PlanInit(ImageConfig{}, RootProbe{HasShell: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Files[0].Content, "set -- '/bin/sh'") {
		t.Errorf("%s", plan.Files[0].Content)
	}
}

func TestResolveUser(t *testing.T) {
	cases := []struct {
		user     string
		uid, gid int
		wantErr  bool
	}{
		{"", 0, 0, false},
		{"root", 0, 0, false},
		{"nginx", 101, 101, false},
		{"101", 101, 101, false},
		{"4242", 4242, 0, false},
		{"nginx:web", 101, 2000, false},
		{"nginx:7", 101, 7, false},
		{"5:6", 5, 6, false},
		{"ghost", 0, 0, true},
		{"nginx:ghost", 0, 0, true},
		{":1", 0, 0, true},
		{"nginx:", 0, 0, true},
		{"-1", 0, 0, true},
	}
	for _, tc := range cases {
		uid, gid, err := ResolveUser(tc.user, passwd, group)
		if (err != nil) != tc.wantErr || (err == nil && (uid != tc.uid || gid != tc.gid)) {
			t.Errorf("ResolveUser(%q) = %d,%d,%v; want %d,%d,err=%v", tc.user, uid, gid, err, tc.uid, tc.gid, tc.wantErr)
		}
	}
}
