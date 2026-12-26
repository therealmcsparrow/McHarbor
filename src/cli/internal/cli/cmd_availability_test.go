// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

// TestAvailabilityUptimeAsksForOneSubject: the subject, its type, the window and the
// environment all reach the route, and both percentages are printed.
func TestAvailabilityUptimeAsksForOneSubject(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/availability/uptime": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"availabilityPercent": 99.25, "healthPercent": 97.5, "upSeconds": 3600, "downSeconds": 27, "transitions": 3})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "availability", "uptime", "web", "--env", "e1", "--window", "7d")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"99.25", "97.5"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("subject_id") != "web" || q.Get("subject_type") != "container" || q.Get("window") != "7d" || q.Get("env") != "e1" {
		t.Fatalf("query = %v", q)
	}
}

// TestAvailabilityTimelinePrintsBuckets: a pod's timeline names its type and prints one row
// per bucket.
func TestAvailabilityTimelinePrintsBuckets(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/availability/timeline": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"subjectType": "k8s_pod", "buckets": []map[string]any{
				{"from": "2026-12-01T00:00:00Z", "to": "2026-12-02T00:00:00Z", "status": "up"},
				{"from": "2026-12-02T00:00:00Z", "to": "2026-12-03T00:00:00Z", "status": "down", "detail": "CrashLoopBackOff"},
			}})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "availability", "timeline", "uid-1", "--env", "e1", "--type", "k8s_pod", "--buckets", "2")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "CrashLoopBackOff") || !strings.Contains(stdout, "2026-12-02T00:00:00Z") {
		t.Fatalf("output:\n%s", stdout)
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("subject_type") != "k8s_pod" || q.Get("buckets") != "2" {
		t.Fatalf("query = %v", q)
	}
}

// TestAvailabilityTypesComeFromTheServer: the plugin types are read from the API, so the
// CLI's own help never names one.
func TestAvailabilityTypesComeFromTheServer(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/availability/subject-types": func(w http.ResponseWriter, _ string) {
			ok(w, []map[string]any{{"type": "container"}, {"type": "demo_guest", "plugin": "addon-demo"}})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "availability", "types", "--env", "e1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "demo_guest") || !strings.Contains(stdout, "addon-demo") {
		t.Fatalf("output:\n%s", stdout)
	}
	cmd := availabilityCommand(&globals{})
	for _, c := range append(cmd.Commands(), cmd) {
		help := c.Long + c.Short + c.Example + c.Flags().FlagUsages()
		if strings.Contains(help, "k8s") || strings.Contains(help, "pod") {
			t.Errorf("%s help names a plugin's subject type", c.Name())
		}
	}
}

// TestAvailabilityRefusesBadInput: a missing environment and an unknown window are usage
// errors before any request is made.
func TestAvailabilityRefusesBadInput(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){})
	if code, _, _ := run(t, f, goodKey, "availability", "uptime", "web", "--env", "e1", "--window", "1y"); code == ExitOK {
		t.Fatal("an unknown window was accepted")
	}
	if code, _, _ := run(t, f, goodKey, "availability", "timeline", "web", "--env", "e1", "--buckets", "0"); code == ExitOK {
		t.Fatal("zero buckets were accepted")
	}
	if len(f.seen()) != 0 {
		t.Fatalf("a refused command still made %d requests", len(f.seen()))
	}
}

// TestAvailabilityListFindsPluginSubjectIds: a Swarm service, a Podman pod and the Kubernetes
// workloads are listed by their type, and the SUBJECT column is the id uptime and timeline take.
func TestAvailabilityListFindsPluginSubjectIds(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/availability/subjects": func(w http.ResponseWriter, _ string) {
			ok(w, []map[string]any{
				{"subjectType": "swarm_service", "subjectId": "e1/svc9", "subjectName": "web", "status": "degraded", "uptime24h": 93.5},
				{"subjectType": "k8s_deployment", "subjectId": "c1/uid7", "subjectName": "api", "status": "up", "uptime24h": 100},
			})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "availability", "list", "--env", "e1", "--type", "swarm_service", "--limit", "50")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"e1/svc9", "degraded", "c1/uid7"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("subject_type") != "swarm_service" || q.Get("per_page") != "50" || q.Get("env") != "e1" || q.Get("page") != "1" {
		t.Fatalf("query = %v", q)
	}
	code, _, stderr = run(t, f, goodKey, "availability", "list", "--env", "e1", "--limit", "500")
	if code == ExitOK || !strings.Contains(stderr, "--limit") {
		t.Fatalf("an oversize --limit must be refused: %d %q", code, stderr)
	}
}

// TestAvailabilitySLASetSendsOnlyWhatWasGiven: a figure left out is stored as no target, no
// subject means the type default, and a bad percentage never leaves the machine.
func TestAvailabilitySLASetSendsOnlyWhatWasGiven(t *testing.T) {
	var body string
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/availability/sla/targets": func(w http.ResponseWriter, b string) { body = b; ok(w, nil) },
	})
	if code, _, stderr := run(t, f, goodKey, "availability", "sla", "set", "--type", "vm", "--env", "e1", "--uptime", "99.5"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	q := f.seen()[len(f.seen())-1].URL.Query()
	if q.Get("subject_type") != "vm" || q.Has("subject_id") || q.Get("env") != "e1" {
		t.Fatalf("query = %v", q)
	}
	if !strings.Contains(body, `"uptimeTarget":99.5`) || !strings.Contains(body, `"availabilityTarget":null`) {
		t.Fatalf("body = %s", body)
	}
	for _, args := range [][]string{{"--uptime", "0"}, {"--availability", "101"}, {}} {
		full := append([]string{"availability", "sla", "set", "web", "--env", "e1"}, args...)
		before := requestCount(f, http.MethodPut, "/api/availability/sla/targets")
		if code, _, _ := run(t, f, goodKey, full...); code == ExitOK {
			t.Errorf("%v was accepted", args)
		}
		if requestCount(f, http.MethodPut, "/api/availability/sla/targets") != before {
			t.Errorf("%v reached the server", args)
		}
	}
}
