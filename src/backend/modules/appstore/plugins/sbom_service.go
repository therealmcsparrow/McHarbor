// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"crypto/ed25519"
	"fmt"
)

// sboms returns the host's SBOM verifier, built on first use.
func (s *Service) sboms() *sbomVerifier {
	s.sbomOnce.Do(func() { s.sbomV = newSBOMVerifier(fetchSBOM, s.sbomKeys) })
	return s.sbomV
}

// sbomKeys returns the release keys that may sign for the index serving downloadURL, and whether that index was verified.
func (s *Service) sbomKeys(downloadURL string) ([]ed25519.PublicKey, bool) {
	return s.trustForURL(downloadURL)
}

// SBOMFor verifies, now and not in the background, the SBOM of slug at version (the newest stable when empty) and
// lists its packages, for the operator who asked to read it.
func (s *Service) SBOMFor(ctx context.Context, slug, version string) (SBOMReport, error) {
	entries, err := s.listCatalogAll(ctx)
	if err != nil {
		return SBOMReport{}, fmt.Errorf("reading plugin catalog: %w", err)
	}
	for _, e := range entries {
		if e.Slug != slug {
			continue
		}
		for _, v := range e.Versions {
			if version == "" || v.Version == version {
				return s.sboms().report(ctx, slug, v)
			}
		}
	}
	return SBOMReport{}, ErrPluginNotFound
}
