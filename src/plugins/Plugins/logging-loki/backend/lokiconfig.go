// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"sort"

	"gopkg.in/yaml.v3"
)

// Paths inside the Loki container. The runtime overrides file is the one Loki rereads every
// runtimeConfigPeriod, which is how a retention change takes effect without a restart.
const (
	lokiConfigPath      = "/etc/loki/mcharbor/config.yaml"
	lokiOverridesPath   = "/etc/loki/mcharbor/overrides.yaml"
	runtimeConfigPeriod = "10s"
)

// renderLokiConfig is Loki's single-binary configuration: filesystem storage on the data
// volume, TSDB v13 with a 24 h index period, multi-tenancy on, and the compactor deleting
// chunks past each tenant's retention_period (Loki docs: operations/storage/retention).
func renderLokiConfig() string {
	return `auth_enabled: true
server:
  http_listen_port: 3100
  grpc_listen_port: 9095
  log_level: warn
common:
  path_prefix: /loki
  replication_factor: 1
  ring:
    kvstore:
      store: inmemory
  storage:
    filesystem:
      chunks_directory: /loki/chunks
      rules_directory: /loki/rules
schema_config:
  configs:
    - from: "2024-04-01"
      store: tsdb
      object_store: filesystem
      schema: v13
      index:
        prefix: index_
        period: 24h
compactor:
  working_directory: /loki/compactor
  retention_enabled: true
  delete_request_store: filesystem
limits_config:
  retention_period: ` + fmt.Sprintf("%dh", DefaultRetentionDays*24) + `
  ingestion_rate_mb: ` + fmt.Sprint(DefaultIngestRateMB) + `
  ingestion_burst_size_mb: ` + fmt.Sprint(DefaultIngestRateMB*2) + `
  max_query_length: 721h
  max_entries_limit_per_query: 1000
  reject_old_samples: true
  reject_old_samples_max_age: 168h
runtime_config:
  file: ` + lokiOverridesPath + `
  period: ` + runtimeConfigPeriod + `
analytics:
  reporting_enabled: false
`
}

// tenantOverride is one tenant's entry in the runtime overrides file.
type tenantOverride struct {
	RetentionPeriod      string `yaml:"retention_period"`
	IngestionRateMB      int    `yaml:"ingestion_rate_mb"`
	IngestionBurstSizeMB int    `yaml:"ingestion_burst_size_mb"`
}

// renderOverrides writes the per-tenant limits as Loki's runtime configuration expects them:
// a top-level overrides map keyed by tenant id. A tenant outside the bounds is refused here
// too, so a bad row can never reach Loki.
func renderOverrides(tenants []Tenant) (string, error) {
	sorted := append([]Tenant(nil), tenants...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].EnvironmentID < sorted[j].EnvironmentID })
	doc := struct {
		Overrides map[string]tenantOverride `yaml:"overrides"`
	}{Overrides: map[string]tenantOverride{}}
	for _, t := range sorted {
		if !validEnvID(t.EnvironmentID) {
			return "", fmt.Errorf("%w: tenant %q", ErrInvalidInput, t.EnvironmentID)
		}
		if err := validRetention(t.RetentionDays, t.IngestRateMB); err != nil {
			return "", err
		}
		doc.Overrides[t.EnvironmentID] = tenantOverride{
			RetentionPeriod:      fmt.Sprintf("%dh", t.RetentionDays*24),
			IngestionRateMB:      t.IngestRateMB,
			IngestionBurstSizeMB: t.IngestRateMB * 2,
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("encoding overrides: %w", err)
	}
	return string(out), nil
}
