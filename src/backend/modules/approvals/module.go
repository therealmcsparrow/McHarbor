// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"

	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it notifies approvers through the push contract and provides the
// subject Proposer, which holds a host subject such as a secret reveal on the same tables.
func init() {
	module.Register(module.New("approvals", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pushc.Key)
		module.Provide(r, approvalsc.ProposerKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			push := module.Need(s, pushc.Key, &err)
			if err != nil {
				return err
			}
			h := Mount(app, push)
			return module.Set(s, approvalsc.ProposerKey, NewProposer(h.svc, h.notifyApprovers))
		})
		return nil
	}))
}
