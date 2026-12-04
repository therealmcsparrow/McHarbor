// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"

	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// ArchiverKey names what archives a removed user's API keys; the composition root supplies
// the api_keys module's service.
var ArchiverKey = module.NewKey[APIKeyArchiver]("users.apikey_archiver")

func init() {
	module.Register(module.New("users", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, ArchiverKey)
		module.Require(r, pushc.Key)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			archiver := module.Need(s, ArchiverKey, &err)
			push := module.Need(s, pushc.Key, &err)
			if err != nil {
				return err
			}
			MountWithAPIKeyArchiver(app, archiver, push)
			return nil
		})
		return nil
	}))
}
