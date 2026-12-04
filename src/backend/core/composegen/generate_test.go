// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composegen

import (
	"errors"
	"fmt"
	"math/rand"
	"net/netip"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"gopkg.in/yaml.v3"
)

// view is the subset of a container both the inspect data and the parsed Compose service can
// state, which is what "inspects equal to the original" means for the expressible fields.
type view struct {
	Image      string
	Env        map[string]string
	Ports      []string
	Volumes    []string
	Restart    string
	Labels     map[string]string
	CapAdd     []string
	Privileged bool
	User       string
	WorkingDir string
	Networks   []string
	MemLimit   int64
	Command    []string
}

func norm(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}

func expectedView(in container.InspectResponse) view {
	v := view{Image: in.Config.Image, Env: map[string]string{}, Labels: map[string]string{}, Command: in.Config.Cmd,
		Privileged: in.HostConfig.Privileged, User: in.Config.User, WorkingDir: in.Config.WorkingDir,
		MemLimit: in.HostConfig.Memory, CapAdd: norm(in.HostConfig.CapAdd)}
	for _, e := range in.Config.Env {
		k, val, _ := strings.Cut(e, "=")
		v.Env[k] = strings.ReplaceAll(val, "$", "$$")
	}
	for k, val := range in.Config.Labels {
		v.Labels[k] = val
	}
	for p, bs := range in.HostConfig.PortBindings {
		for _, b := range bs {
			v.Ports = append(v.Ports, b.HostPort+":"+fmt.Sprint(p.Num())+"/"+string(p.Proto()))
		}
	}
	for _, m := range in.Mounts {
		ro := ""
		if !m.RW {
			ro = ":ro"
		}
		src := m.Source
		if m.Type == mount.TypeVolume {
			src = m.Name
		}
		v.Volumes = append(v.Volumes, src+":"+m.Destination+ro)
	}
	for n := range in.NetworkSettings.Networks {
		v.Networks = append(v.Networks, n)
	}
	if in.HostConfig.RestartPolicy.Name != "no" {
		v.Restart = string(in.HostConfig.RestartPolicy.Name)
	}
	v.Ports, v.Volumes, v.Networks = norm(v.Ports), norm(v.Volumes), norm(v.Networks)
	return v
}

func parsedView(t *testing.T, y string, name string) view {
	t.Helper()
	var f File
	if err := yaml.Unmarshal([]byte(y), &f); err != nil {
		t.Fatalf("generated YAML does not parse: %v\n%s", err, y)
	}
	s := f.Services[name]
	if s == nil {
		t.Fatalf("service %q missing from\n%s", name, y)
	}
	v := view{Image: s.Image, Env: map[string]string{}, Labels: map[string]string{}, Command: s.Command, Privileged: s.Privileged,
		User: s.User, WorkingDir: s.WorkingDir, MemLimit: s.MemLimit, CapAdd: norm(s.CapAdd), Restart: s.Restart}
	for k, val := range s.Environment {
		if val != nil {
			v.Env[k] = *val
		}
	}
	for k, val := range s.Labels {
		v.Labels[k] = val
	}
	for _, p := range s.Ports {
		parts := strings.Split(string(p), "/")
		proto := "tcp"
		if len(parts) == 2 {
			proto = parts[1]
		}
		v.Ports = append(v.Ports, parts[0]+"/"+proto)
	}
	for _, p := range s.Volumes {
		v.Volumes = append(v.Volumes, string(p))
	}
	for n := range s.Networks {
		v.Networks = append(v.Networks, n)
	}
	v.Ports, v.Volumes, v.Networks = norm(v.Ports), norm(v.Volumes), norm(v.Networks)
	return v
}

func randomContainer(r *rand.Rand, i int) container.InspectResponse {
	words := []string{"alpha", "b$ravo", "c h a", "d:e", "f=g", "h'i", "#j", "k\"l", "", "yes", "123", "on", "~", "a,b"}
	pick := func() string { return words[r.Intn(len(words))] }
	id := fmt.Sprintf("%064x", r.Uint64())
	in := container.InspectResponse{
		ID:   id,
		Name: fmt.Sprintf("/app%d", i),
		Config: &container.Config{
			Image: "repo/img:" + pick(), Hostname: id[:12], Env: []string{}, Labels: map[string]string{},
			User: []string{"", "1000", "app:app"}[r.Intn(3)], WorkingDir: []string{"", "/srv"}[r.Intn(2)],
		},
		HostConfig: &container.HostConfig{
			PortBindings:  network.PortMap{},
			RestartPolicy: container.RestartPolicy{Name: []container.RestartPolicyMode{"no", "always", "unless-stopped"}[r.Intn(3)]},
			Privileged:    r.Intn(2) == 0,
		},
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{}},
	}
	for j := 0; j < r.Intn(5); j++ {
		in.Config.Env = append(in.Config.Env, fmt.Sprintf("VAR%d=%s", j, pick()))
		in.Config.Labels[fmt.Sprintf("lbl.%d", j)] = pick()
	}
	for j := 0; j < r.Intn(4); j++ {
		proto := []string{"tcp", "udp"}[r.Intn(2)]
		p := network.MustParsePort(fmt.Sprintf("%d/%s", 1000+j, proto))
		in.HostConfig.PortBindings[p] = []network.PortBinding{{HostPort: fmt.Sprint(8000 + r.Intn(500))}}
	}
	for j := 0; j < r.Intn(4); j++ {
		if r.Intn(2) == 0 {
			in.Mounts = append(in.Mounts, container.MountPoint{Type: mount.TypeBind, Source: fmt.Sprintf("/host/%d", j), Destination: fmt.Sprintf("/data%d", j), RW: r.Intn(2) == 0, Propagation: "rprivate"})
		} else {
			in.Mounts = append(in.Mounts, container.MountPoint{Type: mount.TypeVolume, Name: fmt.Sprintf("vol%d_%d", i, j), Destination: fmt.Sprintf("/vol%d", j), RW: r.Intn(2) == 0})
		}
	}
	for j := 0; j < 1+r.Intn(2); j++ {
		in.NetworkSettings.Networks[fmt.Sprintf("net%d", j)] = &network.EndpointSettings{}
	}
	if r.Intn(2) == 0 {
		in.Config.Cmd = []string{"run", pick()}
	}
	if r.Intn(2) == 0 {
		in.HostConfig.Memory = int64(1+r.Intn(8)) * 1048576
	}
	if r.Intn(2) == 0 {
		in.HostConfig.CapAdd = []string{"NET_ADMIN", "SYS_TIME"}[:1+r.Intn(2)]
	}
	return in
}

// TestRoundTripExpressibleFields generates random containers, converts them and checks the
// parsed Compose service states the same expressible fields the inspect data did.
func TestRoundTripExpressibleFields(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 300; i++ {
		in := randomContainer(r, i)
		res, err := Generate([]Input{{Inspect: in}}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		got, want := parsedView(t, res.YAML, res.Services[0]), expectedView(in)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("iteration %d: round trip differs\n got: %#v\nwant: %#v\n%s", i, got, want, res.YAML)
		}
	}
}

func baseInspect(name string) container.InspectResponse {
	return container.InspectResponse{
		ID: strings.Repeat("a", 64), Name: "/" + name,
		Config:          &container.Config{Image: "img:1", Hostname: strings.Repeat("a", 12), Labels: map[string]string{}},
		HostConfig:      &container.HostConfig{PortBindings: network.PortMap{}, NetworkMode: "bridge"},
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{"bridge": {}}},
	}
}

func hasNote(res *Result, code, service string) bool {
	for _, n := range res.Notes {
		if n.Code == code && n.Service == service {
			return true
		}
	}
	return false
}

func TestLossyFieldsAreListed(t *testing.T) {
	in := baseInspect("web")
	anon := strings.Repeat("b", 64)
	in.Mounts = []container.MountPoint{{Type: mount.TypeVolume, Name: anon, Destination: "/var/lib/x", RW: true}}
	in.HostConfig.AutoRemove = true
	in.HostConfig.PublishAllPorts = true
	in.HostConfig.Links = []string{"/db:/web/database"}
	res, err := Generate([]Input{{Inspect: in}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{NoteAnonymousVolume, NoteAutoRemove, NotePublishAllPorts, NoteLinksDropped, NoteDefaultBridge} {
		if !hasNote(res, code, "web") {
			t.Errorf("missing note %s in %+v", code, res.Notes)
		}
	}
	if !strings.Contains(res.YAML, anon+":/var/lib/x") || !strings.Contains(res.YAML, "external: true") {
		t.Errorf("anonymous volume must survive as an external named volume:\n%s", res.YAML)
	}
}

func TestSecretRefsComeBackAsReferences(t *testing.T) {
	in := baseInspect("api")
	in.Config.Env = []string{"DB_PASSWORD=hunter2", "DB_PASSWORD_FILE=/run/secrets/x", "PLAIN=ok"}
	in.Config.Labels[SecretRefsLabel] = `{"DB_PASSWORD":"${secret:DB}"}`
	res, err := Generate([]Input{{Inspect: in}}, Options{WithholdEnv: func(n, v string) bool { return n == "PLAIN" }})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.YAML, "hunter2") || strings.Contains(res.YAML, "_FILE") {
		t.Fatalf("resolved secret or file variant leaked:\n%s", res.YAML)
	}
	if !strings.Contains(res.YAML, "DB_PASSWORD: ${secret:DB}") || !res.SecretFileMode {
		t.Fatalf("reference not restored:\n%s", res.YAML)
	}
	if strings.Contains(res.YAML, "SecretRefs") || strings.Contains(res.YAML, SecretRefsLabel) {
		t.Fatalf("the refs label is runtime state and must not be copied:\n%s", res.YAML)
	}
	if res.Variables["PLAIN"] != "ok" || !strings.Contains(res.YAML, "PLAIN: ${PLAIN}") {
		t.Fatalf("withheld value must move to variables:\n%s %v", res.YAML, res.Variables)
	}
}

func TestRuntimeLabelsHostnameAndImageDefaultsAreLeftOut(t *testing.T) {
	in := baseInspect("web")
	in.Config.Labels = map[string]string{"com.docker.compose.project": "old", "keep": "me", "from.image": "x"}
	in.Config.Env = []string{"PATH=/bin", "MINE=1"}
	in.Config.Cmd = []string{"serve"}
	res, err := Generate([]Input{{Inspect: in, Image: &ImageDefaults{
		Env: []string{"PATH=/bin"}, Labels: map[string]string{"from.image": "x"}, Cmd: []string{"serve"}}}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	v := parsedView(t, res.YAML, "web")
	if !reflect.DeepEqual(v.Labels, map[string]string{"keep": "me"}) || len(v.Env) != 1 || v.Command != nil {
		t.Fatalf("defaults leaked: %+v\n%s", v, res.YAML)
	}
	if strings.Contains(res.YAML, "hostname") {
		t.Fatalf("the generated hostname is the container id and must not be pinned:\n%s", res.YAML)
	}
	if !hasNote(res, NoteAlreadyCompose, "web") {
		t.Error("a container that already belongs to a project must be flagged")
	}
}

func TestProjectSharesNetworksAndMapsLinks(t *testing.T) {
	a, b := baseInspect("db"), baseInspect("web")
	for _, in := range []*container.InspectResponse{&a, &b} {
		in.HostConfig.NetworkMode = "backend"
		in.NetworkSettings.Networks = map[string]*network.EndpointSettings{"backend": {Aliases: []string{"alias-" + in.Name[1:], in.ID[:12], in.Name[1:]}}}
	}
	b.HostConfig.Links = []string{"/db:/web/database"}
	b.HostConfig.PortBindings = network.PortMap{network.MustParsePort("80/tcp"): {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "8080"}}}
	res, err := Generate([]Input{{Inspect: a}, {Inspect: b}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := yaml.Unmarshal([]byte(res.YAML), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Networks) != 1 || !f.Networks["backend"].External {
		t.Fatalf("one shared external network expected: %+v", f.Networks)
	}
	if got := f.Services["web"].Links; !reflect.DeepEqual(got, []string{"db:database"}) {
		t.Fatalf("links: %v", got)
	}
	if got := f.Services["db"].Networks["backend"].Aliases; !reflect.DeepEqual(got, []string{"alias-db"}) {
		t.Fatalf("aliases must drop the id and the container name: %v", got)
	}
	if got := f.Services["web"].Ports; len(got) != 1 || got[0] != "127.0.0.1:8080:80" {
		t.Fatalf("ports: %v", got)
	}
}

func TestGenerateRefusesNothing(t *testing.T) {
	if _, err := Generate(nil, Options{}); !errors.Is(err, ErrNoContainers) {
		t.Fatalf("got %v", err)
	}
}
