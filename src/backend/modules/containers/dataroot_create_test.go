// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"net/http"
	"slices"
	"testing"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

// defaultBindCreate asks for <root>/web/config/s at the socket path. On its own the path string
// is harmless; it only reaches the socket because step one planted config/s as a link.
const defaultBindCreate = `{"name":"web","image":"docker:cli","defaultBinds":[{"sub":"config/s","target":"/var/run/docker.sock"}]}`

// TestDefaultBindThroughAPlantedSymlinkNeedsHostSelf is review B2, in two steps: a container
// with a default bind plants config/s -> docker.sock in its folder and is removed (its name
// released); a second create reuses the name and binds config/s. The symlink probe must see the
// default bind, refuse ops, run no create and release the claim again.
func TestDefaultBindThroughAPlantedSymlinkNeedsHostSelf(t *testing.T) {
	f := newSPFixture(t)
	res := rooted()
	f.h.svc.SetDataRoot(res)

	step1 := `{"name":"web","image":"alpine","defaultBinds":[{"sub":"config","target":"/config"}]}`
	if code, body := f.do(t, "ops", http.MethodPost, "/containers?env=envA", step1); code != http.StatusCreated {
		t.Fatalf("step 1 create: HTTP %d %s", code, body)
	}
	if err := res.Release(t.Context(), "envA", "container", "web"); err != nil {
		t.Fatal(err)
	}
	f.self.links = map[string]bool{"/srv/r/web/config/s": true}

	assertRefused(t, f, f.self, "default bind through a planted link", "/containers?env=envA", defaultBindCreate, coredocker.HostAccessBindSymlink, "")
	f.self.mu.Lock()
	creates := 0
	for _, c := range f.self.calls {
		if c == "create:web:" {
			creates++
		}
	}
	f.self.mu.Unlock()
	if creates != 1 {
		t.Fatalf("the refused step-2 create reached Docker: %d creates of web", creates)
	}
	helpers := f.self.helpers()
	if len(helpers) == 0 || !slices.Contains(helpers[len(helpers)-1].Cmd, "/srv/r/web/config/s") {
		t.Fatalf("the symlink probe never saw the default bind: %+v", helpers)
	}
	if res.live["container/web"] {
		t.Fatal("a refused create kept its data-root claim")
	}

	if code, body := f.do(t, "root", http.MethodPost, "/containers?env=envA", defaultBindCreate); code != http.StatusCreated {
		t.Fatalf("root (host_self.manage) create: HTTP %d %s; want 201", code, body)
	}
}

// TestFailedCreateReleasesTheDataRootClaim keeps a Docker failure from leaving the name held.
func TestFailedCreateReleasesTheDataRootClaim(t *testing.T) {
	f := newSPFixture(t)
	res := rooted()
	f.h.svc.SetDataRoot(res)
	req := `{"name":"web","image":"alpine","defaultBinds":[{"sub":"config","target":"/config"}]}`
	f.other.failCreate = map[string]bool{"web": true}
	if code, body := f.do(t, "ops", http.MethodPost, "/containers?env=envB", req); code == http.StatusCreated {
		t.Fatalf("create should have failed: %s", body)
	}
	if res.live["container/web"] || !slices.Contains(res.released, "container/web") {
		t.Fatalf("the failed create kept its claim: live=%v released=%v", res.live, res.released)
	}
}

// TestRemovingARootedContainerReleasesItsFolderName releases by the recorded allocation name,
// so a container renamed after create still frees the folder it was given.
func TestRemovingARootedContainerReleasesItsFolderName(t *testing.T) {
	f := newSPFixture(t)
	res := rooted()
	res.live = map[string]bool{"container/web": true}
	f.h.svc.SetDataRoot(res)
	f.other.docs = map[string]string{
		"renamed": `{"Id":"1212121212120000000000000000000000000000000000000000000000000001","Name":"/renamed","State":{"Status":"exited"},` +
			`"Config":{"Image":"alpine","Labels":{"` + dataRootLabel + `":"/srv/r","` + dataRootNameLabel + `":"web"}},"HostConfig":{},"NetworkSettings":{"Networks":{}}}`,
		"plain": `{"Id":"3434343434340000000000000000000000000000000000000000000000000002","Name":"/plain","State":{"Status":"exited"},` +
			`"Config":{"Image":"alpine","Labels":{}},"HostConfig":{},"NetworkSettings":{"Networks":{}}}`,
	}
	if code, body := f.do(t, "ops", http.MethodDelete, "/containers/plain?env=envB", ""); code != http.StatusNoContent {
		t.Fatalf("remove plain: HTTP %d %s", code, body)
	}
	if len(res.released) != 0 {
		t.Fatalf("a container with no data-root label released %v", res.released)
	}
	if code, body := f.do(t, "ops", http.MethodDelete, "/containers/renamed?env=envB", ""); code != http.StatusNoContent {
		t.Fatalf("remove renamed: HTTP %d %s", code, body)
	}
	if !slices.Equal(res.released, []string{"container/web"}) || res.live["container/web"] {
		t.Fatalf("released %v, live %v; want container/web freed", res.released, res.live)
	}
}
