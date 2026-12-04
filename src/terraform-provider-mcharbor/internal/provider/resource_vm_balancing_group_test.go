// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// fakeBalancing stands in for the KVM plugin's balancing group routes.
type fakeBalancing struct {
	mu     sync.Mutex
	groups map[string]map[string]any
	bodies []map[string]any
	auth   []string
	seq    int
	deny   bool
}

func newFakeBalancing() *fakeBalancing { return &fakeBalancing{groups: map[string]map[string]any{}} }

func (f *fakeBalancing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if f.deny {
		writeFail(w, http.StatusForbidden, "ERR_FORBIDDEN", "no")
		return
	}
	var in map[string]any
	if r.Body != nil {
		_ = jsonDecode(r, &in)
	}
	switch {
	case r.URL.Path == "/api/vm-balancing/groups" && r.Method == http.MethodPost:
		f.seq++
		id := fmt.Sprintf("bg%d", f.seq)
		in["id"] = id
		f.groups[id] = in
		f.bodies = append(f.bodies, in)
		writeOK(w, in)
	case strings.HasPrefix(r.URL.Path, "/api/vm-balancing/groups/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/vm-balancing/groups/")
		g, ok := f.groups[id]
		if !ok {
			writeFail(w, http.StatusNotFound, "ERR_NOT_FOUND", "no group")
			return
		}
		switch r.Method {
		case http.MethodPut:
			for k, v := range in {
				g[k] = v
			}
			f.bodies = append(f.bodies, in)
		case http.MethodDelete:
			delete(f.groups, id)
		}
		writeOK(w, g)
	default:
		writeFail(w, http.StatusNotFound, "ERR_NOT_FOUND", "no route "+r.Method+" "+r.URL.Path)
	}
}

func balancingConfig(url, mode, extra string) string {
	return fakeProviderBlock(url) + fmt.Sprintf(`
resource "mcharbor_vm_balancing_group" "g" {
  name            = "rack"
  environment_ids = ["env1", "env2"]
  mode            = %q
%s}
`, mode, extra)
}

// TestVMBalancingGroupLifecycle covers create with defaults, an update that changes the mode and
// threshold, an idle re-plan, import and destroy, all through the plugin's own routes.
func TestVMBalancingGroupLifecycle(t *testing.T) {
	fake := newFakeBalancing()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if len(fake.groups) != 0 {
				return fmt.Errorf("group still present after destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: balancingConfig(srv.URL, "recommend", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "id", "bg1"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "enabled", "true"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "imbalance_threshold", "10"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "max_moves", "3"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "cpu_weight_percent", "50"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "require_approval", "false"),
					func(*terraform.State) error {
						fake.mu.Lock()
						defer fake.mu.Unlock()
						if fake.auth[0] != "Bearer mh_test" {
							return fmt.Errorf("the plugin route was called without the provider's credentials: %v", fake.auth)
						}
						if fmt.Sprint(fake.bodies[0]["cpuWeightPct"]) != "50" || fake.bodies[0]["windowCron"] != "" {
							return fmt.Errorf("create body = %v", fake.bodies[0])
						}
						return nil
					},
				),
			},
			{
				Config: balancingConfig(srv.URL, "automatic", "  window_cron = \"*/30 1-5 * * *\"\n  imbalance_threshold = 20\n  max_moves = 5\n  cpu_weight_percent = 70\n  require_approval = true\n  enabled = false\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "id", "bg1"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "mode", "automatic"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "window_cron", "*/30 1-5 * * *"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "imbalance_threshold", "20"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "max_moves", "5"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "cpu_weight_percent", "70"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "require_approval", "true"),
					resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "enabled", "false"),
				),
			},
			{Config: balancingConfig(srv.URL, "automatic", "  window_cron = \"*/30 1-5 * * *\"\n  imbalance_threshold = 20\n  max_moves = 5\n  cpu_weight_percent = 70\n  require_approval = true\n  enabled = false\n"), PlanOnly: true},
			{ResourceName: "mcharbor_vm_balancing_group.g", ImportState: true, ImportStateVerify: true},
		},
	})
}

// TestVMBalancingGroupGoneFromTheServerIsRecreated checks a group deleted outside Terraform leaves
// state instead of failing the read.
func TestVMBalancingGroupGoneFromTheServerIsRecreated(t *testing.T) {
	fake := newFakeBalancing()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		Steps: []resource.TestStep{
			{Config: balancingConfig(srv.URL, "recommend", "")},
			{
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					fake.groups = map[string]map[string]any{}
				},
				Config: balancingConfig(srv.URL, "recommend", ""),
				Check:  resource.TestCheckResourceAttr("mcharbor_vm_balancing_group.g", "id", "bg2"),
			},
		},
	})
}

// TestVMBalancingGroupRefusalNamesThePermission checks a 403 from the plugin tells the operator
// which key to grant, since the generated permission table knows no plugin route.
func TestVMBalancingGroupRefusalNamesThePermission(t *testing.T) {
	fake := newFakeBalancing()
	fake.deny = true
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		Steps: []resource.TestStep{{
			Config:      balancingConfig(srv.URL, "recommend", ""),
			ExpectError: regexp.MustCompile(`compute\.balance\.manage`),
		}},
	})
}

// TestVMBalancingGroupRejectsAnUnknownModeAtPlanTime checks the mode is validated before a request.
func TestVMBalancingGroupRejectsAnUnknownModeAtPlanTime(t *testing.T) {
	fake := newFakeBalancing()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		Steps: []resource.TestStep{{
			Config:      balancingConfig(srv.URL, "yolo", ""),
			ExpectError: regexp.MustCompile(`must be one of`),
		}},
	})
	if len(fake.auth) != 0 {
		t.Fatalf("a plan-time failure sent %d requests", len(fake.auth))
	}
}

func jsonDecode(r *http.Request, into any) error { return json.NewDecoder(r.Body).Decode(into) }
