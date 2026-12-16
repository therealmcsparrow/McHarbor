// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"time"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/atrest"
)

// init registers the vault module. At mount it seals plaintext credential columns in place
// and then adopts every module-owned credential into the vault; both are idempotent and
// non-fatal, because a credential that cannot move keeps working from its own column. The
// optional stacks dependency only orders this after the stacks module's own at-rest sweep.
func init() {
	module.Register(module.New("secrets", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Optional(r, stacksc.Key)
		r.OnMount(func(ctx context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			Mount(app)
			atrestCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			atrest.Run(atrestCtx, app.DB, app.Encryption, app.Logger)
			cancel()
			if err := coresecrets.NewService(app.DB, app.Encryption, app.RBACService).BootAdopt(ctx); err != nil {
				app.Logger.Error("adopting module credentials into the secrets vault failed", "error", err)
			}
			return nil
		})
		return nil
	}))
}
