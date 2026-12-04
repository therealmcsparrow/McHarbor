// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type fakePipelines struct {
	mu        sync.Mutex
	pipelines map[string]map[string]any
	bodies    []map[string]any
	seq       int
}

func newFakePipelines() *fakePipelines {
	return &fakePipelines{pipelines: map[string]map[string]any{}}
}

func (f *fakePipelines) apply(p map[string]any, in map[string]any) {
	for _, k := range []string{"name", "description", "triggerType", "enabled", "stages"} {
		if v, ok := in[k]; ok && v != nil {
			p[k] = v
		}
	}
	if pv, ok := in["preview"].(map[string]any); ok {
		for k, v := range map[string]string{"ttlHours": "previewTtlHours", "maxConcurrent": "previewMaxConcurrent", "hostnameTemplate": "previewHostnameTemplate",
			"baseDomain": "previewBaseDomain", "ownerUserId": "previewOwnerUserId", "commentEnabled": "previewCommentEnabled"} {
			if val, ok := pv[k]; ok && val != nil {
				p[v] = val
			}
		}
	}
}

func (f *fakePipelines) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	if in != nil {
		f.bodies = append(f.bodies, in)
	}
	switch {
	case r.URL.Path == "/api/gitops/pipelines" && r.Method == http.MethodPost:
		f.seq++
		id := fmt.Sprintf("pl%d", f.seq)
		p := map[string]any{"id": id, "repoId": in["repoId"], "enabled": true, "triggerType": "auto", "description": "",
			"previewTtlHours": 72, "previewMaxConcurrent": 5, "previewHostnameTemplate": "pr-{{pr}}.{{domain}}", "previewBaseDomain": "",
			"previewOwnerUserId": "", "previewCommentEnabled": true}
		f.apply(p, in)
		f.pipelines[id] = p
		writeOK(w, p)
	case strings.HasPrefix(r.URL.Path, "/api/gitops/pipelines/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/gitops/pipelines/")
		p, ok := f.pipelines[id]
		if !ok {
			writeFail(w, http.StatusNotFound, "ERR_NOT_FOUND", "no pipeline")
			return
		}
		switch r.Method {
		case http.MethodPut:
			f.apply(p, in)
		case http.MethodDelete:
			delete(f.pipelines, id)
		}
		writeOK(w, p)
	default:
		writeFail(w, http.StatusNotFound, "ERR_NOT_FOUND", "no route "+r.Method+" "+r.URL.Path)
	}
}

const gitopsPipelineStages = `
  stages = [{
    stage_name            = "prod"
    target_environment_id = "env1"
    branch                = "main"
    compose_path          = "compose.yml"
  }]
`

// TestGitopsPipelineCarriesThePreviewBlock covers create with explicit preview
// settings, a change to one of them that must not resend the others, an idle
// re-plan, import, and a destroy.
func TestGitopsPipelineCarriesThePreviewBlock(t *testing.T) {
	fake := newFakePipelines()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	cfg := func(ttl int) string {
		return fakeProviderBlock(srv.URL) + fmt.Sprintf(`
resource "mcharbor_gitops_pipeline" "p" {
  name                      = "web"
  repo_id                   = "repo1"
  trigger_type              = "pr_preview"
  preview_ttl_hours         = %d
  preview_max_concurrent    = 2
  preview_hostname_template = "pr-{{pr}}.example.test"
  preview_base_domain       = "example.test"
  preview_owner_user_id     = "u1"
  preview_comment_enabled   = false
%s}
`, ttl, gitopsPipelineStages)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if len(fake.pipelines) != 0 {
				return fmt.Errorf("pipeline still present after destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: cfg(24),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "id", "pl1"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_ttl_hours", "24"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_max_concurrent", "2"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_hostname_template", "pr-{{pr}}.example.test"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_base_domain", "example.test"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_owner_user_id", "u1"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_comment_enabled", "false"),
					resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "stages.0.deploy_mode", "auto"),
				),
			},
			{
				PreConfig: func() {
					fake.mu.Lock()
					fake.bodies = nil
					fake.mu.Unlock()
				},
				Config: cfg(48),
				Check: func(*terraform.State) error {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					for _, b := range fake.bodies {
						pv, ok := b["preview"].(map[string]any)
						if !ok {
							continue
						}
						if len(pv) != 1 || pv["ttlHours"] != float64(48) {
							return fmt.Errorf("update must send only the changed preview field, sent %v", pv)
						}
						return nil
					}
					return fmt.Errorf("no update body carried a preview block: %v", fake.bodies)
				},
			},
			{Config: cfg(48), PlanOnly: true},
			{ResourceName: "mcharbor_gitops_pipeline.p", ImportState: true, ImportStateVerify: true},
		},
	})
}

// TestGitopsPipelineLeftOutPreviewKeepsTheServerDefaults checks an unset preview
// block sends nothing, and the defaults the server chose do not plan as drift.
func TestGitopsPipelineLeftOutPreviewKeepsTheServerDefaults(t *testing.T) {
	fake := newFakePipelines()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	cfg := fakeProviderBlock(srv.URL) + `
resource "mcharbor_gitops_pipeline" "p" {
  name    = "web"
  repo_id = "repo1"
  enabled = false
` + gitopsPipelineStages + `}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: accFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: func(s *terraform.State) error {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					if _, sent := fake.bodies[0]["preview"]; sent {
						return fmt.Errorf("an unset preview block was sent: %v", fake.bodies[0])
					}
					return resource.TestCheckResourceAttr("mcharbor_gitops_pipeline.p", "preview_ttl_hours", "72")(s)
				},
			},
			{Config: cfg, PlanOnly: true},
		},
	})
}
