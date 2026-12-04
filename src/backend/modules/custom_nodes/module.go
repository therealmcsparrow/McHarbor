// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ExecutorKey names the sandboxed executor the workflow engine runs custom nodes through.
var ExecutorKey = module.NewKey[*Executor]("custom_nodes.executor")

func init() {
	module.Register(module.New("custom_nodes", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, ExecutorKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			svc, executor := NewRuntimeModule(app)
			MountWithExecutor(app, svc, executor)
			return module.Set(s, ExecutorKey, executor)
		})
		return nil
	}))
}
