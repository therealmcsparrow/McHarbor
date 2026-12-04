// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/kubernetes"
)

const (
	// versionProbeTTL bounds how long one successful /version answer vouches for a cluster
	// address; a connection edit drops it sooner through ClientPool.Remove.
	versionProbeTTL     = 5 * time.Minute
	versionProbeTimeout = 10 * time.Second
	// maxStatusBody caps the reply the transport will buffer to look for a Kubernetes Status.
	maxStatusBody = 64 << 10
	// maxVersionBody caps the /version reply the probe reads; a real one is a few hundred bytes,
	// and the address being probed is exactly the one not yet trusted.
	maxVersionBody = 64 << 10
)

// errVersionBodyTooLarge is the read error the transport returns past maxVersionBody on a probe.
var errVersionBodyTooLarge = errors.New("kubernetes: the /version reply is larger than a version document")

type versionProbeKey struct{}

// capVersionProbe marks ctx so bodyStrippingTransport caps the reply at maxVersionBody.
func capVersionProbe(ctx context.Context) context.Context {
	return context.WithValue(ctx, versionProbeKey{}, true)
}

func isVersionProbe(ctx context.Context) bool {
	v, _ := ctx.Value(versionProbeKey{}).(bool)
	return v
}

// cappedVersionBody fails the read once more than maxVersionBody bytes arrive, so client-go's
// whole-body read stops there instead of buffering whatever the address sends.
type cappedVersionBody struct {
	body io.ReadCloser
	read int64
}

func (c *cappedVersionBody) Read(p []byte) (int, error) {
	if c.read > maxVersionBody {
		return 0, errVersionBodyTooLarge
	}
	if int64(len(p)) > maxVersionBody+1-c.read {
		p = p[:maxVersionBody+1-c.read]
	}
	n, err := c.body.Read(p)
	c.read += int64(n)
	if c.read > maxVersionBody {
		return n, errVersionBodyTooLarge
	}
	return n, err
}

func (c *cappedVersionBody) Close() error { return c.body.Close() }

// errAPIUnverified marks an address that answered the /version probe with a 2xx that is not a
// Kubernetes version document, so nothing it sends may be streamed or echoed to the caller.
var errAPIUnverified = errors.New("kubernetes: the address did not answer like a Kubernetes API server")

// apiTrust records, per cluster connection, that the address answered a real /version probe
// recently. The body-stripping transport reads it to decide whether a Status message may pass.
type apiTrust struct {
	mu       sync.Mutex
	until    time.Time
	now      func() time.Time
	inflight *probeCall
}

// probeCall is one /version probe that concurrent callers wait on and share the result of.
type probeCall struct {
	done chan struct{}
	err  error
}

func newAPITrust(now func() time.Time) *apiTrust {
	if now == nil {
		now = time.Now
	}
	return &apiTrust{now: now}
}

// confirmed reports whether a probe succeeded within the TTL; a nil trust is never confirmed.
func (t *apiTrust) confirmed() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.now().Before(t.until)
}

func (t *apiTrust) confirm() {
	t.mu.Lock()
	t.until = t.now().Add(versionProbeTTL)
	t.mu.Unlock()
}

func (t *apiTrust) revoke() {
	t.mu.Lock()
	t.until = time.Time{}
	t.mu.Unlock()
}

// ensure runs probe unless a recent one succeeded; a nil trust probes every time. Concurrent callers
// share one in-flight probe and its result, failure included, so a dashboard that fires a dozen
// requests at an unreachable cluster costs it one /version; a waiter whose own ctx ends stops waiting.
func (t *apiTrust) ensure(ctx context.Context, probe func(context.Context) error) error {
	if t == nil {
		return probe(ctx)
	}
	for {
		t.mu.Lock()
		if t.now().Before(t.until) {
			t.mu.Unlock()
			return nil
		}
		call := t.inflight
		if call == nil {
			call = &probeCall{done: make(chan struct{})}
			t.inflight = call
			t.mu.Unlock()
			call.err = probe(ctx)
			t.mu.Lock()
			if call.err != nil {
				t.until = time.Time{}
			} else {
				t.until = t.now().Add(versionProbeTTL)
			}
			t.inflight = nil
			t.mu.Unlock()
			close(call.done)
			return call.err
		}
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for the Kubernetes API probe: %w", ctx.Err())
		case <-call.done:
		}
		// The leader's own request ending is not an answer about the cluster, so a waiter
		// that is still live probes again rather than inheriting a cancellation.
		if call.err != nil && (errors.Is(call.err, context.Canceled) || errors.Is(call.err, context.DeadlineExceeded)) && ctx.Err() == nil {
			continue
		}
		return call.err
	}
}

// probeAPIServer asks the address for /version and accepts only a 200 whose JSON carries a
// non-empty gitVersion and major. A transport failure or non-2xx comes back as the plain
// client error (an unreachable cluster); any other 2xx is errAPIUnverified, and the body is
// never quoted in either case.
func probeAPIServer(ctx context.Context, cs *kubernetes.Clientset) error {
	ctx, cancel := context.WithTimeout(capVersionProbe(ctx), versionProbeTimeout)
	defer cancel()
	var code int
	raw, err := cs.Discovery().RESTClient().Get().AbsPath("/version").Do(ctx).StatusCode(&code).Raw()
	if errors.Is(err, errVersionBodyTooLarge) {
		return errAPIUnverified
	}
	if err != nil {
		return fmt.Errorf("probing Kubernetes API server: %w", err)
	}
	if code != http.StatusOK {
		return errAPIUnverified
	}
	var info struct {
		Major      string `json:"major"`
		GitVersion string `json:"gitVersion"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return errAPIUnverified
	}
	if strings.TrimSpace(info.GitVersion) == "" || strings.TrimSpace(info.Major) == "" {
		return errAPIUnverified
	}
	return nil
}
