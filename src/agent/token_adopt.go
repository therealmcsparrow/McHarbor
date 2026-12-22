// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"log/slog"
	"time"
)

// tokenAdoptTimeout bounds the seal written after the first successful connection; it runs before
// the read loop starts, so it must not hold the connection up for long.
const tokenAdoptTimeout = 10 * time.Second

// logTokenSource reports, once at start, where the token came from and what the operator should
// do about it. The token itself is never logged, only its fingerprint.
func logTokenSource(logger *slog.Logger, res resolvedToken) {
	logger.Info("agent token loaded", "source", res.Source, "fingerprint", tokenFingerprint(res.Token))
	for _, w := range res.Warnings {
		logger.Warn("agent token seal", "warning", w)
	}
	switch {
	case res.Source == tokenSourceEnv && !res.Sealable:
		logger.Warn("MCHARBOR_AGENT_TOKEN in the environment is deprecated, and this platform cannot seal it: put the token " +
			"in a file only the agent's account can read and set MCHARBOR_AGENT_TOKEN_FILE")
	case res.Source == tokenSourceEnv && res.SealErr != nil:
		logger.Warn("the token seal could not be opened; using MCHARBOR_AGENT_TOKEN and re-sealing it after the next successful connection",
			"error", res.SealErr)
	case res.Source == tokenSourceEnv && res.EnvReplacesSeal:
		logger.Warn("MCHARBOR_AGENT_TOKEN differs from the sealed token; using MCHARBOR_AGENT_TOKEN and replacing the seal " +
			"after the next successful connection")
	case res.Source == tokenSourceEnv:
		logger.Warn("MCHARBOR_AGENT_TOKEN in the environment is deprecated: the token is sealed after the next successful " +
			"connection, after which the variable can be removed. Prefer MCHARBOR_AGENT_TOKEN_FILE, a mcharbor_agent_token " +
			"secret, or a systemd credential")
	case res.FileStale != "":
		logger.Info("McHarbor rotated the agent token, so the sealed token is used instead of the older one still configured", "configured", res.FileStale)
	case res.EnvStale:
		logger.Warn("MCHARBOR_AGENT_TOKEN holds a token the seal has replaced, so the sealed token is used; remove the variable "+
			"from the agent's unit, compose file or docker run command", "source", res.Source)
	case res.EnvSet:
		logger.Warn("MCHARBOR_AGENT_TOKEN is set but not used; remove it from the agent's unit, compose file or docker run command",
			"source", res.Source)
	}
}

// adoptAgentToken seals a token that came from the environment, once it has authenticated, so the
// operator can drop MCHARBOR_AGENT_TOKEN. A failure is only a warning: the agent keeps running on
// the environment's token and tries again at its next start.
func adoptAgentToken(ctx context.Context, h tokenHost, dataDir string, res resolvedToken, logger *slog.Logger) {
	if !res.NeedsSeal() {
		return
	}
	sealCtx, cancel := context.WithTimeout(ctx, tokenAdoptTimeout)
	defer cancel()
	scheme, err := sealAgentToken(sealCtx, h, dataDir, res.Token)
	if err != nil {
		logger.Warn("sealing the agent token failed; MCHARBOR_AGENT_TOKEN stays required", "dataDir", dataDir, "error", err)
		return
	}
	logger.Warn("the agent token is now sealed; remove MCHARBOR_AGENT_TOKEN from the agent's unit, compose file or docker run command",
		"dataDir", dataDir, "scheme", scheme, "fingerprint", tokenFingerprint(res.Token))
}
