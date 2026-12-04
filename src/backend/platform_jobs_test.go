// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/modules/activity"
	modAgent "github.com/therealmcsparrow/mcharbor/modules/agent"
	"github.com/therealmcsparrow/mcharbor/modules/alerts"
	apikeys "github.com/therealmcsparrow/mcharbor/modules/api_keys"
	modAudit "github.com/therealmcsparrow/mcharbor/modules/audit"
	"github.com/therealmcsparrow/mcharbor/modules/autoheal"
	containerbackups "github.com/therealmcsparrow/mcharbor/modules/container_backups"
	"github.com/therealmcsparrow/mcharbor/modules/containers"
	"github.com/therealmcsparrow/mcharbor/modules/metrics"
	"github.com/therealmcsparrow/mcharbor/modules/push"
	"github.com/therealmcsparrow/mcharbor/modules/reconciler"
)

// movedJobs is every worker platform.go used to start before the first mount and now
// hands to its module: the module name RunJob registers, the key, and the platform call.
var movedJobs = []struct {
	module string
	key    *module.Key[module.Job]
	wiring string
}{
	{"metrics.collector", metrics.CollectorJobKey, "p.addJob(metrics.CollectorJobKey,"},
	{"activity.collector", activity.CollectorJobKey, "p.addJob(activity.CollectorJobKey,"},
	{"containers.health_collector", containers.HealthCollectorJobKey, "p.addJob(containers.HealthCollectorJobKey,"},
	{"agent.health_collector", modAgent.HealthCollectorJobKey, "p.addJob(modAgent.HealthCollectorJobKey,"},
	{"alerts.engine", alerts.EngineJobKey, "p.addJob(alerts.EngineJobKey,"},
	{"audit.log_forwarder", modAudit.LogForwarderJobKey, "p.addJob(modAudit.LogForwarderJobKey,"},
	{"audit.hash_verifier", modAudit.HashVerifierJobKey, "p.addJob(modAudit.HashVerifierJobKey,"},
	{"reconciler.drift_loop", reconciler.DriftLoopJobKey, "p.addJob(reconciler.DriftLoopJobKey,"},
	{"autoheal.engine", autoheal.EngineJobKey, "p.addJob(autoheal.EngineJobKey,"},
	{"push.delivery", push.DeliveryJobKey, "p.addJob(push.DeliveryJobKey,"},
	{"api_keys.usage_recorder", apikeys.UsageRecorderJobKey, "p.addJob(apikeys.UsageRecorderJobKey,"},
	{"container_backups.scheduler", containerbackups.SchedulerJobKey, "p.addJob(containerbackups.SchedulerJobKey,"},
}

// countingJob records how often the host started and stopped it.
type countingJob struct{ starts, stops int }

func (j *countingJob) Start(context.Context) error { j.starts++; return nil }
func (j *countingJob) Stop(context.Context) error  { j.stops++; return nil }

// TestMovedJobsStartAndStopWithTheirModule boots each owning module's registered job module
// alone: the job starts once on Boot, not before, and stops once on Stop.
func TestMovedJobsStartAndStopWithTheirModule(t *testing.T) {
	mods, err := module.Registered()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]module.Module{}
	for _, m := range mods {
		byName[m.Name()] = m
	}
	for _, c := range movedJobs {
		t.Run(c.module, func(t *testing.T) {
			m, ok := byName[c.module]
			if !ok {
				t.Fatalf("no registered module %q: the owning package no longer registers its job", c.module)
			}
			h := module.NewHost(module.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
			if err := h.Add(m); err != nil {
				t.Fatal(err)
			}
			job := &countingJob{}
			if err := module.Supply[module.Job](h, c.key, job); err != nil {
				t.Fatal(err)
			}
			if job.starts != 0 {
				t.Fatal("job started before Boot")
			}
			if err := h.Boot(context.Background()); err != nil {
				t.Fatal(err)
			}
			if job.starts != 1 || job.stops != 0 {
				t.Fatalf("after Boot: starts=%d stops=%d, want 1 and 0", job.starts, job.stops)
			}
			if err := h.Stop(context.Background()); err != nil {
				t.Fatal(err)
			}
			if job.starts != 1 || job.stops != 1 {
				t.Fatalf("after Stop: starts=%d stops=%d, want 1 and 1", job.starts, job.stops)
			}
		})
	}
}

// TestPlatformHandsEveryMovedJobToItsModule fails when platform.go stops recording a moved
// worker, or starts one itself again, before any module mounted.
func TestPlatformHandsEveryMovedJobToItsModule(t *testing.T) {
	raw, err := os.ReadFile("platform.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	for _, c := range movedJobs {
		if !strings.Contains(src, c.wiring) {
			t.Errorf("platform.go no longer records %s (%s)", c.module, c.wiring)
		}
	}
	for _, started := range []string{"p.metricsCollector.Start()", "activityCollector.Start()", "healthCollector.Start()",
		"alertsEngine.Start()", "p.auditLogForwarder.Start(", "auditHashVerifier.Start(", "reconcileLoop.Start(",
		"autohealEngine.Start()", "p.pushSvc.Start(", "apiKeyUsageRecorder.Start(", "scheduler.Start("} {
		if strings.Contains(src, started) {
			t.Errorf("platform.go starts %s itself again, before any module mounted", started)
		}
	}
}
