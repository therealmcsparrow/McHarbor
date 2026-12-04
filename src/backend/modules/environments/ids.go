// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"fmt"
)

// EnvironmentIDs returns every environment id, so a caller that asks RBAC per
// environment (configuration as code) can do so without importing this module.
func (s *Service) EnvironmentIDs(ctx context.Context) ([]string, error) {
	if s == nil {
		return nil, nil
	}
	list, err := s.ListContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	ids := make([]string, 0, len(list))
	for _, e := range list {
		ids = append(ids, e.ID)
	}
	return ids, nil
}
