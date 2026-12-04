// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/contracts/tlsreload"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// NativeHostKey names where a native install keeps its backup keys and how it restarts to
// use a new one; the composition root supplies it, nil inside a container.
var NativeHostKey = module.NewKey[*NativeHost]("settings.native_host")

func init() {
	module.Register(module.New("settings", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, tlsreload.Key)
		module.Require(r, NativeHostKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			tls := module.Need(s, tlsreload.Key, &err)
			native := module.Need(s, NativeHostKey, &err)
			if err != nil {
				return err
			}
			Mount(app, tls, native)
			return nil
		})
		return nil
	}))
}
