// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

var apiPrefix = regexp.MustCompile(`^/v[0-9.]+`)

// fakeImage is one entry of the fake daemon's image list.
type fakeImage struct {
	ID         string
	Tags       []string
	AgeDays    int
	Size       int64
	Labels     map[string]string
	Containers int64
	// Intermediate layers are listed only when the request asks for all images.
	Intermediate bool
}

// fakeDaemon is a Docker API double that records every image removal it is asked for.
type fakeDaemon struct {
	t          *testing.T
	now        time.Time
	images     []fakeImage
	usedBy     map[string]string // image ID -> name of a running container
	stoppedBy  map[string]string // image ID -> name of a stopped container, listed only with all=1
	failRemove map[string]bool
	failList   bool
	failTag    bool
	hang       chan struct{}

	mu      sync.Mutex
	removed []string
	tagged  []string // "repo:tag<-source" for every tag restored
	forced  bool
}

func (d *fakeDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := apiPrefix.ReplaceAllString(r.URL.Path, "")
	if d.hang != nil {
		select {
		case <-d.hang:
		case <-r.Context().Done():
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && path == "/images/json":
		out := make([]map[string]any, 0, len(d.images))
		listAll := r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true"
		for _, im := range d.images {
			if im.Intermediate && !listAll {
				continue
			}
			out = append(out, map[string]any{
				"Id": im.ID, "ParentId": "", "RepoTags": im.Tags, "RepoDigests": []string{},
				"Created": d.now.Add(-time.Duration(im.AgeDays) * 24 * time.Hour).Unix(),
				"Size":    im.Size, "SharedSize": -1, "Labels": im.Labels, "Containers": im.Containers,
			})
		}
		d.write(w, out)
	case r.Method == http.MethodGet && path == "/containers/json":
		if d.failList {
			w.WriteHeader(http.StatusInternalServerError)
			d.write(w, map[string]string{"message": "daemon exploded"})
			return
		}
		out := []map[string]any{}
		for id, name := range d.usedBy {
			out = append(out, map[string]any{"Id": "c-" + name, "Names": []string{"/" + name}, "ImageID": id})
		}
		if r.URL.Query().Get("all") == "1" || r.URL.Query().Get("all") == "true" {
			for id, name := range d.stoppedBy {
				out = append(out, map[string]any{"Id": "c-" + name, "Names": []string{"/" + name}, "ImageID": id})
			}
		}
		d.write(w, out)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/images/") && strings.HasSuffix(path, "/tag"):
		if d.failTag {
			w.WriteHeader(http.StatusInternalServerError)
			d.write(w, map[string]string{"message": "tag store unavailable"})
			return
		}
		d.mu.Lock()
		d.tagged = append(d.tagged, r.URL.Query().Get("repo")+":"+r.URL.Query().Get("tag")+"<-"+strings.TrimSuffix(strings.TrimPrefix(path, "/images/"), "/tag"))
		d.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/images/"):
		id := strings.TrimPrefix(path, "/images/")
		d.mu.Lock()
		if r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true" {
			d.forced = true
		}
		for _, im := range d.images {
			if im.ID == id && len(im.Tags) > 1 {
				d.mu.Unlock()
				w.WriteHeader(http.StatusConflict)
				d.write(w, map[string]string{"message": "conflict: unable to delete, image is referenced in multiple repositories"})
				return
			}
		}
		if d.failRemove[id] {
			d.mu.Unlock()
			w.WriteHeader(http.StatusConflict)
			d.write(w, map[string]string{"message": "conflict: image is referenced in multiple repositories"})
			return
		}
		d.removed = append(d.removed, id)
		d.mu.Unlock()
		d.write(w, []map[string]string{{"Deleted": id}})
	default:
		w.WriteHeader(http.StatusNotFound)
		d.write(w, map[string]string{"message": "not handled: " + r.Method + " " + path})
	}
}

func (d *fakeDaemon) write(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		d.t.Errorf("fake daemon encode: %v", err)
	}
}

func (d *fakeDaemon) removedIDs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.removed...)
}

// newPruneService wires a Service to a fake daemon under environment "env-test".
func newPruneService(t *testing.T, d *fakeDaemon) *Service {
	t.Helper()
	d.t = t
	if d.now.IsZero() {
		d.now = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := docker.NewClientPool(nil, nil, slog.New(slog.NewTextHandler(&strings.Builder{}, nil)))
	pool.SetClient("env-test", cli)
	svc := NewService(pool)
	svc.now = func() time.Time { return d.now }
	return svc
}

func sortedEqual(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, g := range got {
		seen[g]++
	}
	for _, w := range want {
		seen[w]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestPruneSkipsImagesInUse(t *testing.T) {
	d := &fakeDaemon{
		images: []fakeImage{
			{ID: "sha256:used", Tags: []string{"app:1"}, AgeDays: 90, Size: 10, Containers: -1},
			{ID: "sha256:stopped", Tags: []string{"job:1"}, AgeDays: 90, Size: 15, Containers: -1},
			{ID: "sha256:free", Tags: []string{"old:1"}, AgeDays: 90, Size: 20, Containers: -1},
		},
		usedBy:    map[string]string{"sha256:used": "web"},
		stoppedBy: map[string]string{"sha256:stopped": "nightly-job"},
	}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:free"}) {
		t.Fatalf("removed %v, want only the unused image (a stopped or running container's image must stay)", got)
	}
	if out.SpaceReclaimed != 20 {
		t.Errorf("SpaceReclaimed = %d, want 20", out.SpaceReclaimed)
	}
}

func TestPruneSkipsImagesTooNew(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{
		{ID: "sha256:fresh", Tags: []string{"a:1"}, AgeDays: 3, Size: 5},
		{ID: "sha256:stale", Tags: []string{"b:1"}, AgeDays: 30, Size: 7},
	}}
	svc := newPruneService(t, d)
	if _, err := svc.Prune(context.Background(), "env-test", PruneOptions{OlderThanDays: 14}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:stale"}) {
		t.Fatalf("removed %v, want only the image older than 14 days", got)
	}
}

func TestPruneKeepsLabelledImages(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{
		{ID: "sha256:keyonly", Tags: []string{"a:1"}, AgeDays: 40, Labels: map[string]string{"keep": ""}},
		{ID: "sha256:keyval", Tags: []string{"b:1"}, AgeDays: 40, Labels: map[string]string{"tier": "gold"}},
		{ID: "sha256:otherval", Tags: []string{"c:1"}, AgeDays: 40, Labels: map[string]string{"tier": "bronze"}},
		{ID: "sha256:nolabel", Tags: []string{"d:1"}, AgeDays: 40},
	}}
	svc := newPruneService(t, d)
	opts := PruneOptions{KeepLabels: []string{"keep", "tier=gold"}}
	if _, err := svc.Prune(context.Background(), "env-test", opts); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:otherval", "sha256:nolabel"}) {
		t.Fatalf("removed %v, want only images without the key or the key=value pair", got)
	}
}

func TestPruneDanglingOnly(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{
		{ID: "sha256:tagged", Tags: []string{"a:1"}, AgeDays: 40},
		{ID: "sha256:dangling", Tags: nil, AgeDays: 40},
		{ID: "sha256:nonetag", Tags: []string{"<none>:<none>"}, AgeDays: 40},
	}}
	svc := newPruneService(t, d)
	if _, err := svc.Prune(context.Background(), "env-test", PruneOptions{DanglingOnly: true}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:dangling", "sha256:nonetag"}) {
		t.Fatalf("removed %v, want only untagged images", got)
	}
}

func TestPruneDryRunRemovesNothingAndListsWhy(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{
		{ID: "sha256:stale", Tags: []string{"b:1"}, AgeDays: 30, Size: 7},
		{ID: "sha256:fresh", Tags: []string{"a:1"}, AgeDays: 1, Size: 5},
	}}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{OlderThanDays: 14, DryRun: true})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); len(got) != 0 {
		t.Fatalf("a dry run removed %v", got)
	}
	if !out.DryRun || len(out.Candidates) != 1 {
		t.Fatalf("outcome %+v, want one candidate and DryRun set", out)
	}
	c := out.Candidates[0]
	if c.ID != "sha256:stale" || c.Name != "b:1" || c.Size != 7 || c.AgeDays != 30 || c.Reason == "" {
		t.Errorf("candidate %+v lacks image, size, age or reason", c)
	}
	if out.SpaceReclaimed != 7 {
		t.Errorf("a dry run should report the bytes it would free: %d", out.SpaceReclaimed)
	}
}

func TestPruneIgnoresIntermediateLayersInRemovalAndPreview(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{
		{ID: "sha256:leaf", Tags: nil, AgeDays: 40, Size: 100},
		{ID: "sha256:layer", Tags: nil, AgeDays: 40, Size: 900, Intermediate: true},
	}}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{DanglingOnly: true, DryRun: true})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(out.Candidates) != 1 || out.SpaceReclaimed != 100 {
		t.Fatalf("preview counted %d candidates and %d bytes; an intermediate layer is removed with its parent and must not be counted", len(out.Candidates), out.SpaceReclaimed)
	}
	if _, err := svc.Prune(context.Background(), "env-test", PruneOptions{DanglingOnly: true}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:leaf"}) {
		t.Fatalf("removed %v, want only the dangling image, not its layer", got)
	}
}

func TestPruneUntagsAMultiTagImageByReference(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{{ID: "sha256:multi", Tags: []string{"app:1", "app:latest"}, AgeDays: 40, Size: 50}}}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if len(out.Errors) != 0 || len(out.Candidates) != 1 {
		t.Fatalf("a multi-tag image was refused: errors %v, candidates %d", out.Errors, len(out.Candidates))
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"app:1", "app:latest"}) {
		t.Fatalf("removed %v, want each tag untagged by reference", got)
	}
}

func TestPruneRestoresTagsWhenTheLastUntagIsRefused(t *testing.T) {
	d := &fakeDaemon{
		images:     []fakeImage{{ID: "sha256:multi", Tags: []string{"app:1", "app:2", "app:3"}, AgeDays: 40, Size: 50}},
		failRemove: map[string]bool{"app:3": true},
	}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if len(out.Errors) != 1 || len(out.Candidates) != 0 || len(out.ImagesDeleted) != 0 {
		t.Fatalf("errors %v, candidates %d, deleted %d; want one refusal and nothing reported removed", out.Errors, len(out.Candidates), len(out.ImagesDeleted))
	}
	d.mu.Lock()
	tagged := append([]string(nil), d.tagged...)
	d.mu.Unlock()
	want := []string{"docker.io/library/app:1<-sha256:multi", "docker.io/library/app:2<-sha256:multi"}
	if !sortedEqual(tagged, want) {
		t.Fatalf("restored %v, want the untagged tags put back from the image ID, not a tag name, %v", tagged, want)
	}
}

func TestPruneReportsTagsItCouldNotRestore(t *testing.T) {
	d := &fakeDaemon{
		images:     []fakeImage{{ID: "sha256:multi", Tags: []string{"app:1", "app:2"}, AgeDays: 40, Size: 50}},
		failRemove: map[string]bool{"app:2": true},
		failTag:    true,
	}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "tags not restored") || !strings.Contains(out.Errors[0], "app:1") {
		t.Fatalf("errors %v, want the refusal to name the tag that was not restored", out.Errors)
	}
	if out.RestoreFailures != 1 {
		t.Fatalf("RestoreFailures = %d, want 1 for the audit entry", out.RestoreFailures)
	}
	if got := restoreNote(out.RestoreFailures); !strings.Contains(got, "1 with tags not restored") {
		t.Fatalf("restoreNote = %q", got)
	}
}

func TestPruneNeverForces(t *testing.T) {
	d := &fakeDaemon{images: []fakeImage{{ID: "sha256:a", Tags: []string{"a:1"}, AgeDays: 40}}}
	svc := newPruneService(t, d)
	if _, err := svc.Prune(context.Background(), "env-test", PruneOptions{}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if d.forced {
		t.Fatal("prune removed an image with force")
	}
}

func TestPruneKeepsGoingAfterOneFailureAndReportsIt(t *testing.T) {
	d := &fakeDaemon{
		images: []fakeImage{
			{ID: "sha256:bad", Tags: []string{"a:1"}, AgeDays: 40, Size: 1},
			{ID: "sha256:good", Tags: []string{"b:1"}, AgeDays: 40, Size: 2},
		},
		failRemove: map[string]bool{"sha256:bad": true},
	}
	svc := newPruneService(t, d)
	out, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
	if err != nil {
		t.Fatalf("one stuck image must not fail the run: %v", err)
	}
	if got := d.removedIDs(); !sortedEqual(got, []string{"sha256:good"}) {
		t.Fatalf("removed %v", got)
	}
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "conflict") {
		t.Fatalf("errors %v, want the daemon's own message for the stuck image", out.Errors)
	}
	if out.SpaceReclaimed != 2 {
		t.Errorf("SpaceReclaimed = %d, want only the removed image", out.SpaceReclaimed)
	}
}

func TestPruneRemovesNothingWhenContainersCannotBeListed(t *testing.T) {
	d := &fakeDaemon{
		failList: true,
		images:   []fakeImage{{ID: "sha256:a", Tags: []string{"a:1"}, AgeDays: 40, Containers: -1}},
	}
	svc := newPruneService(t, d)
	if _, err := svc.Prune(context.Background(), "env-test", PruneOptions{}); err == nil {
		t.Fatal("prune carried on without knowing which images containers use")
	}
	if got := d.removedIDs(); len(got) != 0 {
		t.Fatalf("removed %v without the in-use cross-reference", got)
	}
}

func TestPruneDockerCallsAreBounded(t *testing.T) {
	d := &fakeDaemon{hang: make(chan struct{})}
	t.Cleanup(func() { close(d.hang) })
	svc := newPruneService(t, d)
	svc.callTimeout = 150 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := svc.Prune(context.Background(), "env-test", PruneOptions{})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a hung daemon produced no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("prune did not honour its per-call timeout")
	}
}

func TestPruneOptionsValidate(t *testing.T) {
	cases := []struct {
		name string
		o    PruneOptions
		ok   bool
	}{
		{"empty", PruneOptions{}, true},
		{"days", PruneOptions{OlderThanDays: 14}, true},
		{"negative days", PruneOptions{OlderThanDays: -1}, false},
		{"huge days", PruneOptions{OlderThanDays: 100000}, false},
		{"blank label", PruneOptions{KeepLabels: []string{"  "}}, false},
		{"key value", PruneOptions{KeepLabels: []string{"a=b"}}, true},
		{"empty key", PruneOptions{KeepLabels: []string{"=b"}}, false},
		{"too many", PruneOptions{KeepLabels: make([]string, 51)}, false},
	}
	for _, c := range cases {
		if err := c.o.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: Validate() = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}
