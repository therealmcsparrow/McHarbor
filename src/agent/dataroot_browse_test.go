// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func browseNames(res BrowseResult) []string {
	out := make([]string, 0, len(res.Entries))
	for _, e := range res.Entries {
		name := e.Name
		if e.Link {
			name += "@"
		}
		out = append(out, name)
	}
	return out
}

func TestBrowseListsFoldersOnly(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/srv/data/Beta", 0, 0o755)
	f.dir("/srv/data/alpha", 0, 0o755)
	f.file("/srv/data/readme.txt")
	f.dir("/mnt/media", 0, 0o755)
	f.symlink("/srv/data/media", "/mnt/media")
	f.symlink("/srv/data/dangling", "/nowhere")
	f.symlink("/srv/data/to-file", "/srv/data/readme.txt")

	res, err := browseDataRootDir(context.Background(), f, "/srv/data", false)
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if got, want := fmt.Sprint(browseNames(res)), "[alpha Beta media@]"; got != want {
		t.Fatalf("entries = %s, want %s", got, want)
	}
	if res.Path != "/srv/data" || res.Parent != "/srv" || res.Truncated || res.ContainerView {
		t.Fatalf("result = %+v", res)
	}
}

func TestBrowseResolvesASymlinkedPath(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/mnt/disk1/apps", 0, 0o755)
	f.symlink("/data", "/mnt/disk1")

	res, err := browseDataRootDir(context.Background(), f, "/data", true)
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if res.Path != "/mnt/disk1" || res.Parent != "/mnt" || !res.ContainerView {
		t.Fatalf("result = %+v", res)
	}
	if got := fmt.Sprint(browseNames(res)); got != "[apps]" {
		t.Fatalf("entries = %s", got)
	}
}

func TestBrowseRootHasNoParent(t *testing.T) {
	f := newFakeDataRootFS()
	f.dir("/srv", 0, 0o755)
	res, err := browseDataRootDir(context.Background(), f, "/", false)
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if res.Parent != "" || fmt.Sprint(browseNames(res)) != "[srv]" {
		t.Fatalf("result = %+v", res)
	}
}

func TestBrowseTruncatesAnOversizedFolder(t *testing.T) {
	f := newFakeDataRootFS()
	for i := range dataRootBrowseMaxEntries + 5 {
		f.dir(fmt.Sprintf("/big/d%04d", i), 0, 0o755)
	}
	res, err := browseDataRootDir(context.Background(), f, "/big", false)
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if !res.Truncated || len(res.Entries) != dataRootBrowseMaxEntries {
		t.Fatalf("truncated = %v, entries = %d", res.Truncated, len(res.Entries))
	}
}

func TestBrowseRefusesMissingAndNonFolderPaths(t *testing.T) {
	f := newFakeDataRootFS()
	f.file("/etc/hosts")
	for p, code := range map[string]string{"/nope": dataRootCodeMissing, "/etc/hosts": dataRootCodeNotDirectory} {
		_, err := browseDataRootDir(context.Background(), f, p, false)
		var refusal *dataRootOpError
		if !errors.As(err, &refusal) || refusal.Code != code {
			t.Fatalf("%s: err = %v, want code %s", p, err, code)
		}
	}
}

func TestBrowseOpRefusesRelativeAndDotDotPaths(t *testing.T) {
	f := newFakeDataRootFS()
	s := &dataRootState{hostRoot: "/", newFS: func(string) (dataRootFS, error) { return f, nil }}
	for _, p := range []string{"srv", "/srv/../etc"} {
		body, err := json.Marshal(BrowseBody{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		_, opErr := s.handleOp(context.Background(), OpBrowse, body, nil)
		if opErr == nil || opErr.Code != dataRootCodeNotAbsolute {
			t.Fatalf("%q: refusal = %+v, want not_absolute", p, opErr)
		}
	}
}
