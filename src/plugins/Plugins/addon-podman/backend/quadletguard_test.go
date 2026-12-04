// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"strings"
	"testing"
)

func TestQuadletNameGrammar(t *testing.T) {
	for _, ok := range []string{"web.container", "db.pod", "app.kube", "a_b-c.1.container"} {
		if !validQuadletName(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "web", "web.service", "web.volume", "../web.container", "a/b.container",
		"-web.container", ".web.container", "web.container\n", strings.Repeat("a", 101) + ".pod"} {
		if validQuadletName(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

const plainContainer = `[Unit]
Description=Web front end
After=network-online.target

[Container]
Image=docker.io/library/nginx:1.27
ContainerName=web
PublishPort=8080:80
Volume=web-data:/usr/share/nginx/html:Z
Volume=/cache
Environment=MODE=prod
Network=web.network
# a comment
; another comment

[Service]
Restart=always

[Install]
WantedBy=multi-user.target default.target
`

func TestQuadletGuardLeavesAnOrdinaryUnitAlone(t *testing.T) {
	cases := map[string]string{
		"web.container": plainContainer,
		"db.pod":        "[Pod]\nPodName=db\nPublishPort=5432:5432\nVolume=pgdata:/var/lib/postgresql\n",
		"app.kube":      "[Kube]\nYaml=app.yaml\nPublishPort=80:80\n\n[Install]\nWantedBy=default.target\n",
	}
	for name, text := range cases {
		fields, err := quadletHostAccess(name, text)
		if err != nil || len(fields) != 0 {
			t.Errorf("%s: fields %v, err %v", name, fields, err)
		}
	}
}

func TestQuadletGuardNamesEveryHostReachingField(t *testing.T) {
	cases := []struct {
		name, text, want string
	}{
		{"a.container", "[Container]\nImage=x\nPodmanArgs=--privileged\n", "Container.PodmanArgs"},
		{"a.container", "[Container]\nImage=x\nPrivileged=true\n", "Container.Privileged"},
		{"a.container", "[Container]\nImage=x\nVolume=/etc:/host-etc\n", "Container.Volume"},
		{"a.container", "[Container]\nImage=x\nVolume=./data:/data\n", "Container.Volume"},
		{"a.container", "[Container]\nImage=x\nVolume=%h/data:/data\n", "Container.Volume"},
		{"a.container", "[Container]\nImage=x\nMount=type=bind,source=/,destination=/host\n", "Container.Mount"},
		{"a.container", "[Container]\nImage=x\nNetwork=host\n", "Container.Network"},
		{"a.container", "[Container]\nImage=x\nUserNS=host\n", "Container.UserNS"},
		{"a.container", "[Container]\nImage=x\nAddCapability=SYS_ADMIN\n", "Container.AddCapability"},
		{"a.container", "[Container]\nImage=x\nAddDevice=/dev/sda\n", "Container.AddDevice"},
		{"a.container", "[Container]\nImage=x\nSecurityLabelDisable=true\n", "Container.SecurityLabelDisable"},
		{"a.container", "[Container]\nImage=x\nEnvironmentFile=/etc/shadow\n", "Container.EnvironmentFile"},
		{"a.container", "[Container]\nImage=x\n\n[Service]\nExecStartPre=/bin/sh -c 'id > /root/x'\n", "Service.ExecStartPre"},
		{"a.container", "[Container]\nImage=x\n\n[Service]\nUser=root\n", "Service.User"},
		{"a.container", "[Unit]\nOnFailure=reboot.target\n[Container]\nImage=x\n", "Unit.OnFailure"},
		{"a.container", "[Container]\nImage=x\n[Install]\nAlias=sshd.service\n", "Install.Alias"},
		{"a.container", "[Container]\nImage=x\nPodmanArgs=--net=\\\n  host\n", "Container.PodmanArgs"},
		{"p.pod", "[Pod]\nNetwork=host\n", "Pod.Network"},
		{"p.pod", "[Pod]\nPodmanArgs=--share=pid\n", "Pod.PodmanArgs"},
		{"k.kube", "[Kube]\nYaml=/etc/secret.yaml\n", "Kube.Yaml"},
		{"k.kube", "[Kube]\nYaml=app.yaml\nConfigMap=../cm.yaml\n", "Kube.ConfigMap"},
	}
	for _, tc := range cases {
		fields, err := quadletHostAccess(tc.name, tc.text)
		if err != nil {
			t.Errorf("%q: %v", tc.text, err)
			continue
		}
		found := false
		for _, f := range fields {
			if strings.HasPrefix(f, tc.want) {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: fields %v, want %s", tc.text, fields, tc.want)
		}
	}
}

func TestQuadletGuardRefusesWhatItCannotRead(t *testing.T) {
	cases := []struct{ name, text string }{
		{"a.container", ""},
		{"a.container", "Image=x\n"},
		{"a.container", "[Container]\nthis is not a key\n"},
		{"a.container", "[Container\nImage=x\n"},
		{"a.container", "[Pod]\nPodName=x\n"},
		{"a.container", "[Container]\nImage=x\n[Kube]\nYaml=a.yaml\n"},
		{"a.container", "[Container]\nContainerName=x\n"},
		{"k.kube", "[Kube]\nPublishPort=80:80\n"},
		{"p.pod", "[Pod]\nServiceName=other\n"},
		{"a.container", "[X-Custom]\nFoo=bar\n[Container]\nImage=x\n"},
		{"a.container", strings.Repeat("#", maxQuadletContent+1)},
		// Podman continues only a key=value line, so a split key name is a line it rejects.
		{"a.container", "[Container]\nImage=x\nPodman\\\nArgs=--privileged\n"},
		// A comment inside a continued value is read differently by systemd and older Podman.
		{"a.container", "[Container]\nImage=x\nVolume=data:/data \\\n# note\n:Z\n"},
	}
	for _, tc := range cases {
		if _, err := quadletHostAccess(tc.name, tc.text); !errors.Is(err, ErrInvalidQuadlet) {
			t.Errorf("%s %q: got %v, want ErrInvalidQuadlet", tc.name, tc.text, err)
		}
	}
}

// hasField reports whether fields names section.key, whatever its line.
func hasField(fields []string, want string) bool {
	for _, f := range fields {
		if strings.HasPrefix(f, want+" ") {
			return true
		}
	}
	return false
}

// The cases the CMP-5b security review proved slipped through the guard.
func TestQuadletGuardReviewBypasses(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"comment line never continues", "[Container]\nImage=alpine\n# x \\\nPodmanArgs=--privileged --volume=/:/host\n", "Container.PodmanArgs"},
		{"semicolon comment never continues", "[Container]\nImage=alpine\n; x \\\nPodmanArgs=--privileged\n", "Container.PodmanArgs"},
		{"log file path", "[Container]\nImage=alpine\nLogDriver=k8s-file\nLogOpt=path=/etc/profile.d/x.sh\n", "Container.LogOpt"},
		{"log file path, any case", "[Container]\nImage=alpine\nLogOpt= PATH =/etc/x\n", "Container.LogOpt"},
		{"wants a host unit", "[Unit]\nWants=debug-shell.service\n[Container]\nImage=alpine\n", "Unit.Wants"},
		{"conflicts with a host unit", "[Unit]\nConflicts=sshd.service\n[Container]\nImage=alpine\n", "Unit.Conflicts"},
		{"requires a host unit among siblings", "[Unit]\nRequires=web.service sshd.service\n[Container]\nImage=alpine\n", "Unit.Requires"},
		{"binds to a host unit", "[Unit]\nBindsTo=sshd.service\n[Container]\nImage=alpine\n", "Unit.BindsTo"},
		{"part of a host unit", "[Unit]\nPartOf=sshd.service\n[Container]\nImage=alpine\n", "Unit.PartOf"},
		{"upholds a host unit", "[Unit]\nUpholds=debug-shell.service\n[Container]\nImage=alpine\n", "Unit.Upholds"},
		{"on success", "[Unit]\nOnSuccess=reboot.target\n[Container]\nImage=alpine\n", "Unit.OnSuccess"},
		{"joins a host namespace", "[Unit]\nJoinsNamespaceOf=sshd.service\n[Container]\nImage=alpine\n", "Unit.JoinsNamespaceOf"},
		{"required by a host unit", "[Container]\nImage=alpine\n[Install]\nRequiredBy=sshd.service\n", "Install.RequiredBy"},
		{"quoted mount keys", "[Container]\nImage=alpine\nMount=\"type\"=bind,\"source\"=/,destination=/host\n", "Container.Mount"},
		{"quoted volume source", "[Container]\nImage=alpine\nVolume=\"/etc\":/x\n", "Container.Volume"},
		{"escaped volume source", "[Container]\nImage=alpine\nVolume=\\x2fetc:/x\n", "Container.Volume"},
		{"quoted network", "[Container]\nImage=alpine\nNetwork='host'\n", "Container.Network"},
		{"two mounts in one value", "[Container]\nImage=alpine\nMount=type=volume,source=a,destination=/a type=bind,src=/,dst=/h\n", "Container.Mount"},
		{"specifier in network", "[Container]\nImage=alpine\nNetwork=%i\n", "Container.Network"},
		{"another container's network", "[Container]\nImage=alpine\nNetwork=container:admin\n", "Container.Network"},
		{"host network, upper case", "[Container]\nImage=alpine\nNetwork=HOST\n", "Container.Network"},
		{"slirp4netns host loopback", "[Container]\nImage=alpine\nNetwork=slirp4netns:allow_host_loopback=true\n", "Container.Network"},
		{"slirp4netns host loopback later", "[Container]\nImage=alpine\nNetwork=slirp4netns:enable_ipv6=true,allow_host_loopback=1\n", "Container.Network"},
		{"pasta -T", "[Container]\nImage=alpine\nNetwork=pasta:-T,5432\n", "Container.Network"},
		{"pasta -U bundled", "[Container]\nImage=alpine\nNetwork=pasta:-4U53\n", "Container.Network"},
		{"pasta tcp-ns", "[Container]\nImage=alpine\nNetwork=pasta:--tcp-ns=5432\n", "Container.Network"},
		{"pasta abbreviated tcp-ns", "[Container]\nImage=alpine\nNetwork=pasta:--tcp-n,5432\n", "Container.Network"},
		{"pasta map-host-loopback", "[Container]\nImage=alpine\nNetwork=pasta:--map-host-loopback,10.0.2.2\n", "Container.Network"},
		{"pasta map-gw", "[Container]\nImage=alpine\nNetwork=pasta:--map-gw\n", "Container.Network"},
		{"pod joins another container's network", "[Pod]\nNetwork=container:admin\n", "Pod.Network"},
		{"user namespace of another container", "[Container]\nImage=alpine\nUserNS=container:admin\n", "Container.UserNS"},
		{"continued value, either join", "[Container]\nImage=alpine\nVolume=/et\\\nc:/x\n", "Container.Volume"},
	}
	for _, tc := range cases {
		fields, err := quadletHostAccess("web.container", tc.text)
		if strings.HasPrefix(tc.want, "Pod.") {
			fields, err = quadletHostAccess("p.pod", tc.text)
		}
		if err != nil || !hasField(fields, tc.want) {
			t.Errorf("%s: fields %v, err %v, want %s", tc.name, fields, err, tc.want)
		}
	}
}

func TestQuadletGuardLeavesSafeValuesAlone(t *testing.T) {
	cases := map[string]string{
		"log options":          "[Container]\nImage=x\nLogDriver=k8s-file\nLogOpt=max-size=10mb\nLogOpt=tag=web\n",
		"own service":          "[Unit]\nWants=web.service\n[Container]\nImage=x\n",
		"network-online":       "[Unit]\nWants=network-online.target\nRequires=network-online.target\nAfter=network-online.target sshd.service\nBefore=sshd.service\n[Container]\nImage=x\n",
		"plain networks":       "[Container]\nImage=x\nNetwork=bridge\nNetwork=none\nNetwork=pasta\nNetwork=slirp4netns:enable_ipv6=true,allow_host_loopback=false\nNetwork=web.network\n",
		"pasta without access": "[Container]\nImage=x\nNetwork=pasta:--no-map-gw,-t,8080\n",
		"keep-id":              "[Container]\nImage=x\nUserNS=keep-id\n",
		"continued safe value": "[Container]\nImage=x\nEnvironment=A=1 \\\n  B=2\n",
	}
	for name, text := range cases {
		fields, err := quadletHostAccess("web.container", text)
		if err != nil || len(fields) != 0 {
			t.Errorf("%s: fields %v, err %v", name, fields, err)
		}
	}
}

// A dependency on a unit another quadlet in the directory generates is allowed; the guard
// asks for the directory only when a dependency names something other than the unit itself.
func TestQuadletGuardAllowsDependenciesOnSiblingQuadlets(t *testing.T) {
	asked := 0
	siblings := func() ([]string, error) {
		asked++
		return []string{"db.container", "cache.pod", "app.kube", "web.container"}, nil
	}
	ok := "[Unit]\nRequires=db.service cache-pod.service\nBindsTo=app.service\nPartOf=cache-pod.service\n[Container]\nImage=x\n"
	if fields, err := quadletHostAccessWith("web.container", ok, siblings); err != nil || len(fields) != 0 {
		t.Fatalf("siblings: fields %v, err %v", fields, err)
	}
	if asked != 1 {
		t.Fatalf("the directory was listed %d times, want once", asked)
	}
	for _, bad := range []string{
		"[Unit]\nWants=sshd.service\n[Container]\nImage=x\n",
		"[Unit]\nWants=cache.service\n[Container]\nImage=x\n",
		"[Unit]\nWants=db-network.service\n[Container]\nImage=x\n",
		"[Unit]\nWants=%n\n[Container]\nImage=x\n",
	} {
		if fields, err := quadletHostAccessWith("web.container", bad, siblings); err != nil || !hasField(fields, "Unit.Wants") {
			t.Errorf("%q: fields %v, err %v", bad, fields, err)
		}
	}
	asked = 0
	if _, err := quadletHostAccessWith("web.container", "[Unit]\nWants=web.service\n[Container]\nImage=x\n", siblings); err != nil || asked != 0 {
		t.Fatalf("own service listed the directory %d times, err %v", asked, err)
	}
	listErr := errors.New("agent offline")
	if _, err := quadletHostAccessWith("web.container", "[Unit]\nWants=db.service\n[Container]\nImage=x\n",
		func() ([]string, error) { return nil, listErr }); !errors.Is(err, listErr) || errors.Is(err, ErrInvalidQuadlet) {
		t.Fatalf("a failed listing must fail closed and not read as a bad unit: %v", err)
	}
}

// Without a way to read the pod the guard cannot vouch for it, so Pod= needs host_self.manage;
// a Pod= that names no .pod file is malformed.
func TestQuadletGuardHoldsAnUnreadablePodToHostSelf(t *testing.T) {
	fields, err := quadletHostAccess("web.container", "[Container]\nImage=x\nPod=db.pod\n")
	if err != nil || !hasField(fields, "Container.Pod") {
		t.Fatalf("fields %v, err %v", fields, err)
	}
	for _, pod := range []string{"db", "db.container", "../db.pod", "db.pod extra"} {
		if _, err := quadletHostAccess("web.container", "[Container]\nImage=x\nPod="+pod+"\n"); !errors.Is(err, ErrInvalidQuadlet) {
			t.Errorf("Pod=%s: %v", pod, err)
		}
	}
	if !reservedQuadletName("systemd-resolved.container") || reservedQuadletName("sshd.pod") || reservedQuadletName("web.container") {
		t.Fatal("reserved-name table")
	}
}
