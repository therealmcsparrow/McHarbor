// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import (
	"context"

	metricsc "github.com/therealmcsparrow/mcharbor/core/contracts/metrics"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module. It mounts the metrics routes and provides the container sampler
// other modules read recorded samples through.
func init() {
	module.Register(module.New("metrics", func(r module.Registrar) error {
		module.Require(r, router.AppKey)
		module.Provide(r, metricsc.SamplerKey)
		r.OnMount(func(_ context.Context, s *module.Scope) error {
			app, err := module.Get(s, router.AppKey)
			if err != nil {
				return err
			}
			Mount(app)
			return module.Set[metricsc.ContainerSampler](s, metricsc.SamplerKey, NewSampler(app.DB))
		})
		return nil
	}))
}
