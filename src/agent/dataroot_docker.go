// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// dataRootDockerInfoTimeout bounds the /info call one validation makes; a wedged daemon
// then costs a validation ten seconds rather than holding it forever.
const dataRootDockerInfoTimeout = 10 * time.Second

// dataRootDockerInfoLimit caps the /info body read; the real one is a few kilobytes.
const dataRootDockerInfoLimit = 1 << 20

// parseDockerRootDir returns DockerRootDir from a daemon /info body when it is a clean
// absolute path, else "" so a malformed answer never widens or narrows the deny list.
func parseDockerRootDir(body []byte) string {
	var info struct {
		DockerRootDir string `json:"DockerRootDir"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return ""
	}
	p := info.DockerRootDir
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p {
		return ""
	}
	return p
}

// dataRootDockerRootLookup asks the daemon at dockerHost for its DockerRootDir, so a data
// root is refused around a daemon moved off /var/lib/docker. It answers "" when the daemon
// cannot be asked, leaving the static deny list in force.
func dataRootDockerRootLookup(dockerHost string, logger *slog.Logger) func(context.Context) string {
	if dockerHost == "" {
		return nil
	}
	client := NewProxy(dockerHost, logger).httpClient
	return func(ctx context.Context) string {
		ctx, cancel := context.WithTimeout(ctx, dataRootDockerInfoTimeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/info", nil)
		if err != nil {
			return ""
		}
		resp, err := client.Do(req)
		if err != nil {
			logger.Warn("data root: Docker daemon info unavailable; its root is not on the deny list", "error", err)
			return ""
		}
		defer func() { errlog.Log(resp.Body.Close()) }()
		if resp.StatusCode != http.StatusOK {
			logger.Warn("data root: Docker daemon info refused", "status", resp.StatusCode)
			return ""
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, dataRootDockerInfoLimit))
		if err != nil {
			logger.Warn("data root: reading Docker daemon info failed", "error", err)
			return ""
		}
		return parseDockerRootDir(body)
	}
}
