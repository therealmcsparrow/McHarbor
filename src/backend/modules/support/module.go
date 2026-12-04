// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package support

import (
	"context"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// LogRingKey names the ring of recent log lines; the composition root builds it with the
// logger, before any module, so the bundle holds boot lines too.
var LogRingKey = module.NewKey[*LogRing]("support.logring")

func init() {
	module.Register(module.New("support", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, LogRingKey)
		module.Require(r, clusterc.Key)
		module.Require(r, tlsreload.Key)
		var svc *Service
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			logs := module.Need(s, LogRingKey, &err)
			cluster := module.Need(s, clusterc.Key, &err)
			tls := module.Need(s, tlsreload.Key, &err)
			if err != nil {
				return err
			}
			svc = Mount(app, logs, cluster, tls) //nolint:contextcheck // the module's Mount takes its lifetime from app's background context, which outlives the boot ctx
			return nil
		})
		r.OnStop(func(context.Context) error {
			svc.Close()
			return nil
		})
		return nil
	}))
}
