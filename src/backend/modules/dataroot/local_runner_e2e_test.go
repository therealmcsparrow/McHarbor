// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build e2e

package dataroot

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

// recordingRunner is the real local runner with every helper it starts recorded, so a test can
// show which paths were ever bound writable.
func recordingRunner(w *world) (*hostRunner, func() [][]string) {
	h := NewLocalRunner(w.pool, w.data).(*hostRunner)
	var mu sync.Mutex
	var seen [][]string
	h.container = func(ctx context.Context, cli *dockerclient.Client, cfg *container.Config, host *container.HostConfig) ([]byte, error) {
		mu.Lock()
		seen = append(seen, slices.Clone(host.Binds))
		mu.Unlock()
		return runHelperContainer(ctx, cli, cfg, host)
	}
	return h, func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

func writableBinds(helpers [][]string) []string {
	var out []string
	for _, binds := range helpers {
		for _, b := range binds {
			if !strings.HasSuffix(b, ":ro") {
				out = append(out, b)
			}
		}
	}
	return out
}

func localValidate(t *testing.T, h *hostRunner, root string) ValidateResult {
	t.Helper()
	res, err := call[ValidateResult](context.Background(), func(ctx context.Context, op string, body []byte) ([]byte, error) {
		return h.Run(ctx, e2eEnv, op, body)
	}, OpValidate, ValidateBody{Path: root})
	if err != nil {
		t.Fatalf("validate %s: %v", root, err)
	}
	return res
}

func TestE2ELocalValidateTwoPhase(t *testing.T) {
	w := newWorld(t, "lv")
	ok := path.Join(w.dir, "ok")
	ro := path.Join(w.dir, "ro")
	link := path.Join(w.dir, "link")
	w.sh(fmt.Sprintf("mkdir -p %s %s && chmod 755 %s %s && ln -s /etc %s", ok, ro, ok, ro, link))

	t.Run("writable-safe-folder", func(t *testing.T) {
		h, seen := recordingRunner(w)
		res := localValidate(t, h, ok)
		if !res.OK || len(res.Errors) != 0 || hasCode(res.Warnings, CheckWriteProbePending) {
			t.Fatalf("validate %s = %+v", ok, res)
		}
		if got := writableBinds(seen()); !slices.Equal(got, []string{ok + ":" + ok + ":rw"}) || len(seen()) != 2 {
			t.Fatalf("helpers %v: want phase 1 read-only and one probe helper binding only %s", seen(), ok)
		}
	})
	for name, root := range map[string]string{"etc": "/etc", "symlinked-root": link} {
		t.Run("refused-"+name, func(t *testing.T) {
			h, seen := recordingRunner(w)
			res := localValidate(t, h, root)
			if res.OK || !hasCode(res.Errors, "denied_path") {
				t.Fatalf("validate %s = %+v, want denied_path", root, res)
			}
			if len(seen()) != 1 || len(writableBinds(seen())) != 0 {
				t.Fatalf("SEC a refused root reached a writable helper: %v", seen())
			}
		})
	}
	t.Run("read-only-folder", func(t *testing.T) {
		nsenter := func(args string) (string, bool) {
			return w.shOK(fmt.Sprintf("docker run --rm --name %s-nsenter --privileged --pid=host %s nsenter -t 1 -m -- %s", w.prefix, w.image, args))
		}
		if out, ok := nsenter(fmt.Sprintf("sh -c 'mount --bind %s %s && mount -o remount,bind,ro %s'", ro, ro, ro)); !ok {
			t.Fatalf("read-only bind: %s", out)
		}
		t.Cleanup(func() {
			if out, ok := nsenter("umount " + ro); !ok {
				t.Logf("unmount %s: %s", ro, out)
			}
		})
		h, seen := recordingRunner(w)
		res := localValidate(t, h, ro)
		if res.OK || !hasCode(res.Errors, "not_writable") {
			t.Fatalf("validate %s = %+v, want not_writable", ro, res)
		}
		if len(seen()) != 2 {
			t.Fatalf("helpers %v: want not_writable from the probe helper (phase 2)", seen())
		}
	})
}

func TestE2ELocalPlanMeasuresThroughput(t *testing.T) {
	w := newWorld(t, "lp")
	w.setRoot(w.A, 0)
	c := w.addContainer("c")
	w.sh(fmt.Sprintf("echo data > %s/%s/data/f", w.A, c))
	plan, err := w.svc.MovePlan(context.Background(), e2eEnv, MovePlanInput{ToRoot: w.B, Items: []Selection{sel("container", c)}})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.ThroughputBps <= 0 {
		t.Fatalf("plan throughput = %d, want a measured value", plan.ThroughputBps)
	}
	if entries := w.sh("ls -A " + w.B); entries != "" {
		t.Fatalf("the probes left %q in the new root", entries)
	}
}

func localMkdir(h *hostRunner, root, rel string) (MkdirResult, error) {
	return call[MkdirResult](context.Background(), func(ctx context.Context, op string, body []byte) ([]byte, error) {
		return h.Run(ctx, e2eEnv, op, body)
	}, OpMkdir, MkdirBody{Root: root, Rel: rel})
}

// TestE2ELocalMkdirVerifiesTheBoundRoot is the mkdir half of sec B1: the helper binds the root
// writable only beside the read-only host view, and the agent proves the two are one folder
// before it creates anything, so a root swapped for a symlink is never followed.
func TestE2ELocalMkdirVerifiesTheBoundRoot(t *testing.T) {
	w := newWorld(t, "mk")
	root := path.Join(w.dir, "root")
	elsewhere := path.Join(w.dir, "elsewhere")
	w.sh(fmt.Sprintf("rm -rf %s %s %s.orig && mkdir -p %s %s && chmod 755 %s %s", root, elsewhere, root, root, elsewhere, root, elsewhere))

	t.Run("matching-root", func(t *testing.T) {
		h, seen := recordingRunner(w)
		res, err := localMkdir(h, root, "web")
		if err != nil || res.Path != path.Join(root, "web") {
			t.Fatalf("mkdir = %+v, %v", res, err)
		}
		if !exists(path.Join(root, "web")) {
			t.Fatal("the folder was not created")
		}
		if got := writableBinds(seen()); !slices.Equal(got, []string{root + ":" + root + ":rw"}) {
			t.Fatalf("helpers %v: want only the root writable, at its own path", seen())
		}
	})
	t.Run("symlink-swapped-root", func(t *testing.T) {
		w.sh(fmt.Sprintf("mv %s %s.orig && ln -s %s %s", root, root, elsewhere, root))
		h, _ := recordingRunner(w)
		res, err := localMkdir(h, root, "app")
		var refusal *coreagent.DataRootError
		if !errors.As(err, &refusal) || refusal.Code != "root_mismatch" {
			t.Fatalf("mkdir through a swapped root = %+v, %v; want root_mismatch", res, err)
		}
		if left := w.sh("ls -A " + elsewhere); left != "" {
			t.Fatalf("SEC mkdir followed the swapped root and created %q in its target", left)
		}
		if exists(path.Join(root+".orig", "app")) {
			t.Fatal("mkdir created the folder in the original root")
		}
	})
}
