// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import "context"

// RepoBranch returns the branch repository id is configured to track and whether the
// repository exists, so a reader (configuration as code) needs no Repo type of this module.
func (s *Service) RepoBranch(ctx context.Context, id string) (string, bool, error) {
	repo, err := s.RepoByID(ctx, id)
	if err != nil || repo == nil {
		return "", false, err
	}
	return repo.Branch, true, nil
}
