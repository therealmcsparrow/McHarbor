// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
)

// SBOMCoverage answers which image digests have a stored SBOM. It satisfies the
// compliance packs' SBOMCoverage contract structurally, so neither module imports the other.
type SBOMCoverage struct {
	store *SBOMStore
}

// NewSBOMCoverage gives the compliance packs read access to the SBOM store;
// main.go passes it to compliancepacks.Mount.
func NewSBOMCoverage(db *sql.DB) *SBOMCoverage {
	return &SBOMCoverage{store: NewSBOMStore(db)}
}

// SBOMCoverage reports which of imageIDs have a stored SBOM. Digests are global,
// so envID is accepted for the contract and does not narrow the lookup.
func (c *SBOMCoverage) SBOMCoverage(ctx context.Context, _ string, imageIDs []string) (map[string]bool, error) {
	return c.store.CoveredDigests(ctx, imageIDs)
}
