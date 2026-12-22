// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it notifies approvers through the push contract and provides the
// subject Proposer, which holds a host subject such as a secret reveal on the same tables, and the
// step-up parker, which holds a route call its API-key caller could not step up for.
func init() {
	module.Register(module.New("approvals", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Require(r, pushc.Key)
		module.Require(r, apikeysc.VouchedKeyIssuersKey)
		module.Provide(r, approvalsc.ProposerKey)
		module.Provide(r, approvalsc.StepUpKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			var err error
			app := module.Need(s, router.AppKey, &err)
			push := module.Need(s, pushc.Key, &err)
			issuers := module.Need(s, apikeysc.VouchedKeyIssuersKey, &err)
			if err != nil {
				return err
			}
			h := Mount(app, push)
			h.issuers = issuers
			if err := module.Set(s, approvalsc.StepUpKey, NewStepUpParker(h.svc, h.notifyApprovers, h.auditPark)); err != nil {
				return err
			}
			return module.Set(s, approvalsc.ProposerKey, NewProposer(h.svc, h.notifyApprovers))
		})
		return nil
	}))
}
