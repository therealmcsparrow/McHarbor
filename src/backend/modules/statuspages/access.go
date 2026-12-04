// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"fmt"
)

// EnvAccess answers whether a user may view containers or stacks in an environment.
// It is a consumer-side interface because this module may not import rbac's wiring,
// and a nil EnvAccess denies everything.
type EnvAccess interface {
	// CanView reports whether userID holds the view permission for kind in envID.
	CanView(ctx context.Context, userID, envID, kind string) (bool, error)
}

// viewFilter memoises one caller's answers for the length of one request.
type viewFilter struct {
	access EnvAccess
	userID string
	memo   map[[2]string]bool
}

func (s *Service) filterFor(userID string) *viewFilter {
	return &viewFilter{access: s.access, userID: userID, memo: map[[2]string]bool{}}
}

func (f *viewFilter) can(ctx context.Context, envID, kind string) (bool, error) {
	if f.access == nil || f.userID == "" {
		return false, nil
	}
	key := [2]string{envID, kind}
	if v, ok := f.memo[key]; ok {
		return v, nil
	}
	v, err := f.access.CanView(ctx, f.userID, envID, kind)
	if err != nil {
		return false, fmt.Errorf("checking environment access: %w", err)
	}
	f.memo[key] = v
	return v, nil
}

// split separates a page's items into those the caller may see and those it may not.
func (f *viewFilter) split(ctx context.Context, items []Item) (visible, hidden []Item, err error) {
	visible, hidden = []Item{}, []Item{}
	for _, it := range items {
		ok, err := f.can(ctx, it.EnvironmentID, it.Kind)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			visible = append(visible, it)
		} else {
			hidden = append(hidden, it)
		}
	}
	return visible, hidden, nil
}

// restrict rewrites p for the caller: hidden items are dropped and counted.
func (f *viewFilter) restrict(ctx context.Context, p *Page) error {
	visible, hidden, err := f.split(ctx, p.Items)
	if err != nil {
		return err
	}
	p.Items, p.HiddenItems = visible, len(hidden)
	return nil
}
