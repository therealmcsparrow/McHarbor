// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"testing"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
)

func TestCopyHelperSpecMountsTheSourceReadOnly(t *testing.T) {
	src, err := copyHelperSpec("img", containersc.Source{Volume: "web_data"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if src.Volume != "web_data" || src.Target != copyMountPoint || !src.ReadOnly {
		t.Fatalf("source volume spec = %+v; want web_data read-only at %s", src, copyMountPoint)
	}
	dst, err := copyHelperSpec("img", containersc.Source{Path: "/srv/app/"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(dst.Binds) != 1 || dst.Binds[0].Source != "/srv/app" || !dst.Binds[0].Writable {
		t.Fatalf("target folder spec = %+v; want /srv/app writable", dst)
	}
	ro, err := copyHelperSpec("img", containersc.Source{Path: "/srv/app"}, true)
	if err != nil || ro.Binds[0].Writable {
		t.Fatalf("a source folder must be bound read-only: %+v, %v", ro, err)
	}
}

func TestCopyHelperSpecRefusesAmbiguousOrRelativeSources(t *testing.T) {
	for name, src := range map[string]containersc.Source{
		"none":     {},
		"both":     {Volume: "v", Path: "/srv"},
		"relative": {Path: "srv/app"},
		"root":     {Path: "/"},
		"dotdot":   {Path: "/srv/../"},
	} {
		if _, err := copyHelperSpec("img", src, true); !errors.Is(err, containersc.ErrInvalidSource) {
			t.Errorf("%s: copyHelperSpec = %v; want ErrInvalidSource", name, err)
		}
	}
}

func TestCopyTimeoutsFollowTheCallersDeadline(t *testing.T) {
	if got := deadlineOr(context.Background(), time.Minute); got != time.Minute {
		t.Fatalf("no deadline = %s; want the fallback", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Hour)
	defer cancel()
	if got := deadlineOr(ctx, time.Minute); got < 4*time.Hour {
		t.Fatalf("a 5h deadline gave %s; a large copy must get the time its caller sized for it", got)
	}
}

func TestParseMeasureReadsFilesAndBytes(t *testing.T) {
	files, bytes, err := parseMeasure("12\n4096\n")
	if err != nil || files != 12 || bytes != 4096 {
		t.Fatalf("parseMeasure = %d, %d, %v; want 12, 4096", files, bytes, err)
	}
	if _, _, err := parseMeasure("oops"); err == nil {
		t.Fatal("parseMeasure accepted output that is not two numbers")
	}
}
