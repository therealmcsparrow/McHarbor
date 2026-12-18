-- Copyright (c) 2026 McSparrow. All rights reserved.
-- McHarbor is licensed under the McHarbor License. See LICENSE for details.

ALTER TABLE gitops_pipelines ADD COLUMN preview_route_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pipelines ADD COLUMN preview_route_environment_id TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pipelines ADD COLUMN preview_route_target TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pipelines ADD COLUMN preview_route_port INTEGER NOT NULL DEFAULT 0;

ALTER TABLE gitops_pr_previews ADD COLUMN route_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pr_previews ADD COLUMN route_environment_id TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pr_previews ADD COLUMN route_hostname TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pr_previews ADD COLUMN route_owner_user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pr_previews ADD COLUMN route_status TEXT NOT NULL DEFAULT '';
ALTER TABLE gitops_pr_previews ADD COLUMN route_warning TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_gitops_pr_previews_route ON gitops_pr_previews(route_hostname);
