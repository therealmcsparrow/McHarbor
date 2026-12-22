// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package unseal is the vault seal's module: the unseal page's routes, enable, disable, the
// passphrase, seal now, credential reset and the seal settings, over the core/unseal controller.
package unseal

import (
	"context"
	"strings"
	"sync"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/inapp"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// init registers the module; without the controller (a build without the seal) it mounts nothing.
func init() {
	module.Register(module.New("unseal", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, core.ControllerKey)
		module.Optional(r, keyring.Key)
		module.Optional(r, clusterc.Key)
		var (
			svc    *Service
			cancel context.CancelFunc = func() {}
			done   chan struct{}
			nodes  sync.WaitGroup
		)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			ctl, ok := module.Lookup(s, core.ControllerKey)
			if !ok || ctl == nil || app == nil {
				return nil
			}
			ring, _ := module.Lookup(s, keyring.Key)
			cluster, _ := module.Lookup(s, clusterc.Key)
			deps := Deps{Controller: ctl, Ring: ring, Cluster: cluster, Demo: coredemo.Active, Logger: app.Logger, Driver: ctl.Driver()}
			if app.Config != nil {
				deps.EnvKeyConfigured = strings.TrimSpace(app.Config.EncryptionKey) != ""
			}
			if app.DB != nil {
				database := app.DB
				deps.Notify = func(ctx context.Context, rec inapp.Record) error {
					return inapp.CreateBroadcastContext(ctx, database, rec)
				}
			}
			svc = NewService(deps)
			Mount(app, NewHandler(app, svc))
			// The previous master's envelope goes once nothing needs it: checked at start and after an unseal.
			ctl.OnUnseal("unseal.prune_previous", func(ctx context.Context) { prune(ctx, svc) })
			return nil
		})
		r.OnStart(func(boot context.Context) error {
			if svc == nil {
				return nil
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.WithoutCancel(boot))
			if svc.shared() && !coredemo.Active() {
				nodes.Add(1)
				// goroutine lifecycle: follows the seal until OnStop cancels ctx and waits for it.
				go func() {
					defer nodes.Done()
					svc.RunNode(ctx)
				}()
			}
			if svc.ctl().Sealed() {
				return nil
			}
			done = make(chan struct{})
			// goroutine lifecycle: one prune pass, cancelled and joined by OnStop.
			go func() {
				defer close(done)
				prune(ctx, svc)
			}()
			return nil
		})
		r.OnStop(func(context.Context) error {
			cancel()
			nodes.Wait()
			if done != nil {
				<-done
			}
			return nil
		})
		return nil
	}))
}

func prune(ctx context.Context, svc *Service) {
	if err := svc.PrunePreviousMaster(ctx); err != nil {
		svc.d.Logger.Warn("checking whether the previous master is still needed failed; it is kept", "error", err)
	}
}
