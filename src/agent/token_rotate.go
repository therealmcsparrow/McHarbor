// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// tokenRotateTimeout bounds storing a rotated token; McHarbor waits longer than this for the answer.
const tokenRotateTimeout = 30 * time.Second

var (
	errRotateUnsupported   = errors.New("this agent cannot store a token on this host")
	errRotateNotPersistent = errors.New("the agent's data directory is inside its container, so a stored token would be lost when the container is recreated; mount a volume on it")
	errRotateNotAdopted    = errors.New("the stored token is not the one the agent would use at its next start")
)

// token is what the agent authenticates with now: the one it started with, or the last one rotated in.
func (a *Agent) token() string {
	if t := a.rotatedToken.Load(); t != nil {
		return *t
	}
	return a.cfg.AgentToken
}

// tokenRotateCapabilities reports CapabilityTokenRotate where a new token could be kept.
func (a *Agent) tokenRotateCapabilities() []string {
	if a.tokenHost == nil || !a.tokenHost.canSeal {
		return nil
	}
	return []string{CapabilityTokenRotate}
}

// handleTokenRotate stores a token McHarbor sent and answers whether it did. McHarbor accepts the old and
// the new token until it reads the answer, so losing the connection here locks nobody out.
func (a *Agent) handleTokenRotate(ctx context.Context, conn *websocket.Conn, reqID, token string) {
	a.rotateMu.Lock()
	defer a.rotateMu.Unlock()
	reply := &TokenRotatePayload{Success: true}
	if err := a.rotateToken(ctx, token); err != nil {
		a.logger.Warn("storing the rotated agent token failed", "error", err)
		reply = &TokenRotatePayload{ErrorCode: rotateErrorCode(err), Error: err.Error()}
	} else {
		a.logger.Info("the agent token was rotated by McHarbor", "fingerprint", tokenFingerprint(token))
	}
	writeMu.Lock()
	err := conn.WriteJSON(WSMessage{Type: MsgTokenRotateResponse, ID: reqID, TokenRotate: reply})
	writeMu.Unlock()
	if err != nil {
		a.logger.Warn("answering the token rotation failed", "error", err)
	}
}

func rotateErrorCode(err error) string {
	switch {
	case errors.Is(err, errRotateUnsupported):
		return TokenRotateErrUnsupported
	case errors.Is(err, errRotateNotPersistent):
		return TokenRotateErrNotPersistent
	}
	return TokenRotateErrFailed
}

// rotateToken seals token and switches to it. Every token still configured on the host is recorded as
// superseded, first in the list so no later rotation drops it, and the result is read back the way the
// next start will read it before the agent relies on it.
func (a *Agent) rotateToken(parent context.Context, token string) error {
	if a.tokenHost == nil || !a.tokenHost.canSeal {
		return errRotateUnsupported
	}
	h := *a.tokenHost
	if h.persistent != nil && !h.persistent(a.cfg.DataDir) {
		return errRotateNotPersistent
	}
	// Not the connection's context: once writing starts, a dropped connection must not stop it halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), tokenRotateTimeout)
	defer cancel()
	configured := []string{h.getenv(agentTokenEnv)}
	if res, found, err := resolveTokenFiles(h); err != nil {
		return err
	} else if found {
		configured = append(configured, res.Token)
	}
	if _, err := sealAgentToken(ctx, h, a.cfg.DataDir, token, append(configured, a.token())...); err != nil {
		return err
	}
	res, err := resolveAgentToken(ctx, h, a.cfg.DataDir)
	if err != nil {
		return err
	}
	if res.Token != strings.TrimSpace(token) {
		return errRotateNotAdopted
	}
	a.rotatedToken.Store(&res.Token)
	return nil
}

// onOwnMount reports whether dir is on a volume or bind mount rather than in the container's own
// filesystem, which is thrown away with the container. An unreadable mount table means no.
func onOwnMount(dir string) bool {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false
	}
	return mountKeeps(string(raw), dir)
}

// mountKeeps finds the mount dir is on in a mountinfo table and reports whether it outlives the container.
func mountKeeps(mountinfo, dir string) bool {
	dir = filepath.ToSlash(filepath.Clean(dir))
	best, keeps := "", false
	for _, line := range strings.Split(mountinfo, "\n") {
		before, after, ok := strings.Cut(line, " - ")
		fields, tail := strings.Fields(before), strings.Fields(after)
		if !ok || len(fields) < 5 || len(tail) == 0 {
			continue
		}
		point := fields[4]
		if dir != point && !strings.HasPrefix(dir, strings.TrimSuffix(point, "/")+"/") {
			continue
		}
		if len(point) >= len(best) {
			best, keeps = point, point != "/" && tail[0] != "tmpfs" && tail[0] != "overlay"
		}
	}
	return keeps
}
