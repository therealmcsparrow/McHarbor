// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"
	"testing"
	"time"
)

func TestRecentContainerSamplesAveragesTheWindowPerContainer(t *testing.T) {
	db := openPushSinkDB(t)
	now := time.Now().UTC()
	rows := []struct {
		id  string
		at  time.Time
		cpu float64
		mem int64
	}{
		{"a", now.Add(-20 * time.Second), 40, 100},
		{"a", now.Add(-50 * time.Second), 60, 300},
		{"a", now.Add(-10 * time.Minute), 99, 999}, // outside the window
		{"b", now.Add(-20 * time.Second), 10, 50},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO container_metrics (id, environment_id, container_id, container_name, cpu_percent, mem_used, mem_limit, sampled_at)
			VALUES (?, 'env', ?, ?, ?, ?, 1000, ?)`, r.id+r.at.String(), r.id, r.id, r.cpu, r.mem, r.at.Format(dbTimeLayout)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := NewSampler(db).RecentContainerSamples(context.Background(), "env", []string{"a", "b", "ghost"}, now.Add(-2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	a := got["a"]
	if a.Samples != 2 || a.CPUPercent != 50 || a.MemUsed != 200 || a.MemLimit != 1000 {
		t.Fatalf("a = %+v, want 2 samples, 50 cpu, 200 mem of 1000", a)
	}
	if got["b"].CPUPercent != 10 {
		t.Fatalf("b = %+v", got["b"])
	}
	if _, ok := got["ghost"]; ok {
		t.Fatal("a container with no samples must be absent so the caller can tell no data from idle")
	}
}

func TestRecentContainerSamplesWithNoIDsReadsNothing(t *testing.T) {
	got, err := NewSampler(openPushSinkDB(t)).RecentContainerSamples(context.Background(), "env", nil, time.Now())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
