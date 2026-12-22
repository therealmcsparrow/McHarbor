// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/contracts/agentws"
	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// ClassifierKey and IngesterKey name the offline replay collaborators; the composition
// root supplies the activity and metrics implementations, so neither module is imported.
var (
	ClassifierKey = module.NewKey[OfflineEventClassifier]("agent.offline_classifier")
	IngesterKey   = module.NewKey[OfflineMetricsIngester]("agent.offline_ingester")
)

func init() { module.Register(module.New("agent", register)) }

// register mounts the agent routes, provides the WebSocket handler demo mode serves its
// simulated agents on, and runs the ping loop that marks silent agents disconnected.
func register(r module.Registrar) error {
	module.Require(r, router.AppKey)
	module.Require(r, ClassifierKey)
	module.Require(r, IngesterKey)
	module.Provide(r, agentws.Key)
	module.Optional(r, fingerprints.Key)
	module.Optional(r, unseal.Key)
	var app *router.AppDeps
	var gate unseal.Gate
	r.OnMount(func(_ context.Context, s *module.Scope) error {
		var err error
		gate, _ = module.Lookup(s, unseal.Key)
		app = module.Need(s, router.AppKey, &err)
		classifier := module.Need(s, ClassifierKey, &err)
		ingester := module.Need(s, IngesterKey, &err)
		if err != nil {
			return err
		}
		// The encryption status page counts agent tokens still fingerprinted with the pre-ring key.
		if reg, ok := module.Lookup(s, fingerprints.Key); ok && app.DB != nil && app.Encryption != nil {
			fp := NewService(app.DB, app.Encryption, nil, "")
			reg.Add(fp.CountLegacyFingerprints)
			reg.AddMover(fp.RefingerprintLegacy)
		}
		return module.Set(s, agentws.Key, MountWithOfflineBridges(app, classifier, ingester, r.Hooks()))
	})
	var cancel context.CancelFunc = func() {}
	r.OnStart(func(boot context.Context) error {
		unseal.RunNowOrOnUnseal(boot, gate, "agent.fingerprints", func(ctx context.Context) { refingerprintAtStart(ctx, app) })
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
		// goroutine lifecycle: ends when OnStop cancels ctx.
		go app.AgentPool.StartPingLoop(ctx, app.DB)
		return nil
	})
	r.OnStop(func(context.Context) error {
		cancel()
		return nil
	})
	return nil
}

// refingerprintAtStartTimeout bounds the boot-time pass so a slow database delays start-up by
// seconds, not a minute; what it does not finish, the next boot or the encryption sweep moves.
const refingerprintAtStartTimeout = 15 * time.Second

// refingerprintAtStart moves agent-token fingerprints to the ring key once per boot (the ring is
// loaded before modules start), so agents that never reconnect do not hold the status count up.
// A failure is logged and boot continues: the on-handshake fallback still authenticates them.
func refingerprintAtStart(boot context.Context, app *router.AppDeps) {
	if app == nil || app.DB == nil || app.Encryption == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(boot), refingerprintAtStartTimeout)
	defer cancel()
	svc := NewService(app.DB, app.Encryption, nil, "")
	moved, err := svc.RefingerprintLegacy(ctx)
	if err != nil {
		app.Logger.Warn("re-fingerprinting agent tokens at start failed", "moved", moved, "error", err)
		return
	}
	if moved > 0 {
		app.Logger.Info("agent token fingerprints moved to the key ring", "moved", moved)
	}
	if err := svc.FillVerifiers(ctx); err != nil {
		app.Logger.Warn("storing agent token verifiers failed; those agents wait for the unseal after a sealed start", "error", err)
	}
}
