// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCleanDataRootPrefixRefusesWhatCannotBeARoot(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"/":             "",
		"srv/data":      "",
		"./data":        "",
		"/srv/data/":    "/srv/data",
		"/srv//data":    "/srv/data",
		"/srv/data/../": "/srv",
	}
	for in, want := range cases {
		if got := cleanDataRootPrefix(in); got != want {
			t.Errorf("cleanDataRootPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSwapPrefixLeavesASiblingPrefixAlone(t *testing.T) {
	cases := []struct {
		in, want string
		changed  bool
	}{
		{"/srv/data/web/app", "/mnt/new/web/app", true},
		{"/srv/data", "/mnt/new", true},
		{"/srv/data2/web", "/srv/data2/web", false},
		{"/srv/database", "/srv/database", false},
		{"/srv", "/srv", false},
		{"/srv/data//web/", "/mnt/new/web", true},
	}
	for _, c := range cases {
		got, changed := swapPrefix(c.in, "/srv/data", "/mnt/new")
		if got != c.want || changed != c.changed {
			t.Errorf("swapPrefix(%q) = %q %v, want %q %v", c.in, got, changed, c.want, c.changed)
		}
	}
}

const generatedKube = `# Save the output of this file and use kubectl create -f to import it into Kubernetes.
apiVersion: v1
kind: Pod
metadata:
  name: web
spec:
  containers:
  - name: app
    image: docker.io/library/nginx:1.27
    env:
    - name: DATA
      value: /srv/data/web/app/data
    volumeMounts:
    - mountPath: /data
      name: srv-data-web-app-data-host-0
    - mountPath: /other
      name: srv-data2-other-host-1
    - mountPath: /cache
      name: cache-pvc
  volumes:
  - hostPath:
      path: /srv/data/web/app/data
      type: Directory
    name: srv-data-web-app-data-host-0
  - hostPath:
      path: /srv/data2/other
      type: Directory
    name: srv-data2-other-host-1
  - name: cache-pvc
    persistentVolumeClaim:
      claimName: cache
`

func TestKubeHostPathsListsEveryHostPath(t *testing.T) {
	paths, err := kubeHostPaths(generatedKube)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/srv/data/web/app/data", "/srv/data2/other"}
	if !slices.Equal(paths, want) {
		t.Fatalf("got %v, want %v", paths, want)
	}
}

func TestRepointKubeRewritesOnlyHostPathsUnderTheOldPrefix(t *testing.T) {
	out, changed, err := repointKube(generatedKube, "/srv/data", "/mnt/new")
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	paths, err := kubeHostPaths(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/mnt/new/web/app/data", "/srv/data2/other"}; !slices.Equal(paths, want) {
		t.Fatalf("paths after repoint %v, want %v", paths, want)
	}
	if !strings.Contains(out, "value: /srv/data/web/app/data") {
		t.Fatalf("an env value is not a mount and must stay as written:\n%s", out)
	}
	again, changed, err := repointKube(out, "/srv/data", "/mnt/new")
	if err != nil || changed || again != out {
		t.Fatalf("a second repoint must change nothing: changed %v err %v", changed, err)
	}
}

const rootedContainer = "[Unit]\nDescription=Web\n\n[Container]\nImage=docker.io/library/nginx:1.27\n" +
	"Volume=/srv/data/web/app/data:/data:ro\n" +
	"Volume=/srv/data2/other:/other\n" +
	"Volume=web-cache:/cache\n" +
	"Mount=type=bind,source=/srv/data/web/app/cfg,destination=/cfg,ro=true\n" +
	"Environment=DATA=/srv/data/web/app/data\n\n[Install]\nWantedBy=default.target\n"

func TestQuadletHostPathsListsVolumeAndBindSourcesUnderTheRoot(t *testing.T) {
	paths, reason := quadletHostPaths("web.container", rootedContainer, "/srv/data")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if want := []string{"/srv/data/web/app/data", "/srv/data/web/app/cfg"}; !slices.Equal(paths, want) {
		t.Fatalf("got %v, want %v", paths, want)
	}
}

func TestRepointQuadletRewritesOnlySourcesUnderTheOldPrefix(t *testing.T) {
	out, changed, err := repointQuadlet("web.container", rootedContainer, "/srv/data", "/mnt/new")
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	want := strings.NewReplacer(
		"Volume=/srv/data/web/app/data:/data:ro", "Volume=/mnt/new/web/app/data:/data:ro",
		"source=/srv/data/web/app/cfg,", "source=/mnt/new/web/app/cfg,",
	).Replace(rootedContainer)
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
	if _, changed, err := repointQuadlet("web.container", out, "/srv/data", "/mnt/new"); err != nil || changed {
		t.Fatalf("a second repoint must change nothing: changed %v err %v", changed, err)
	}
}

func TestRepointQuadletKeepsCRLF(t *testing.T) {
	crlf := strings.ReplaceAll(rootedContainer, "\n", "\r\n")
	out, changed, err := repointQuadlet("web.container", crlf, "/srv/data", "/mnt/new")
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}
	if !strings.Contains(out, "Volume=/mnt/new/web/app/data:/data:ro\r\n") || strings.Count(out, "\r\n") != strings.Count(crlf, "\r\n") {
		t.Fatalf("line endings changed:\n%q", out)
	}
}

func TestQuadletFormsTheMoveCannotRewriteAreNotMovable(t *testing.T) {
	cases := map[string]string{
		"quoted":    "[Container]\nImage=x\nVolume=\"/srv/data/web\":/data\n",
		"specifier": "[Container]\nImage=x\nVolume=/srv/data/%N:/data\n",
		"continued": "[Container]\nImage=x\nVolume=/srv/data/web:\\\n/data\n",
		"glob":      "[Container]\nImage=x\nMount=type=glob,source=/srv/data/web/*,destination=/g\n",
	}
	for name, content := range cases {
		paths, reason := quadletHostPaths("web.container", content, "/srv/data")
		if reason != reasonMountUnsupported {
			t.Errorf("%s: reason %q (paths %v), want %s", name, reason, paths, reasonMountUnsupported)
		}
		if _, _, err := repointQuadlet("web.container", content, "/srv/data", "/mnt/new"); !errors.Is(err, ErrDataRootUnsupported) {
			t.Errorf("%s: repoint err %v, want ErrDataRootUnsupported", name, err)
		}
	}
}

func TestQuadletOutsideTheRootIsNotListed(t *testing.T) {
	content := "[Container]\nImage=x\nVolume=/srv/data2/web:/data\nVolume=%h/srv/data:/h\nVolume=named:/n\n"
	if paths, reason := quadletHostPaths("web.container", content, "/srv/data"); len(paths) != 0 || reason != "" {
		t.Fatalf("got %v %q", paths, reason)
	}
}

func TestParseDataRootRef(t *testing.T) {
	good := map[string][2]string{
		"pod:web":               {"pod", "web"},
		"quadlet:web.container": {"quadlet", "web.container"},
		"quadlet:data.pod":      {"quadlet", "data.pod"},
	}
	for ref, want := range good {
		kind, name, err := parseDataRootRef(ref)
		if err != nil || kind != want[0] || name != want[1] {
			t.Errorf("%s: %s %s %v", ref, kind, name, err)
		}
	}
	for _, ref := range []string{"", "web", "pod:", "pod:../x", "vm:web", "quadlet:web.kube", "quadlet:a/b.container", "quadlet:web"} {
		if _, _, err := parseDataRootRef(ref); !errors.Is(err, ErrDataRootRef) {
			t.Errorf("%q: err %v, want ErrDataRootRef", ref, err)
		}
	}
}

func TestQuadletPodNameFollowsPodName(t *testing.T) {
	if got := quadletPodName("data.pod", "[Pod]\nPublishPort=80\n"); got != "systemd-data" {
		t.Fatalf("default pod name %q", got)
	}
	if got := quadletPodName("data.pod", "[Pod]\nPodName=storage\n"); got != "storage" {
		t.Fatalf("PodName %q", got)
	}
}
