// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"errors"
	"fmt"

	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

// GenerateSPDX produces and stores imageRef's SPDX document with the digest-pinned Syft
// image, run on envID itself, so a build gets SPDX whether or not an installed scanner
// writes it; it replaces any earlier SPDX document of the same digest.
func (s *SBOMService) GenerateSPDX(ctx context.Context, envID, imageRef string) (SBOMRecord, error) {
	if s.pool == nil {
		return SBOMRecord{}, errors.New("scans: no docker pool")
	}
	digest, _, err := s.inspectImage(ctx, envID, imageRef)
	if err != nil {
		return SBOMRecord{}, err
	}
	cli, err := s.pool.GetContext(ctx, envID)
	if err != nil {
		return SBOMRecord{}, fmt.Errorf("getting docker client: %w", err)
	}
	doc, err := newSyftRunner().run(ctx, cli, imageRef)
	if err != nil {
		return SBOMRecord{}, err
	}
	pkgs, err := ParseSBOM(plugin.SBOMFormatSPDX, doc)
	if err != nil {
		return SBOMRecord{}, err
	}
	return s.store.Save(ctx, SBOMRecord{
		ImageDigest:   digest,
		Format:        plugin.SBOMFormatSPDX,
		ImageRef:      imageRef,
		Scanner:       SyftScanner,
		EnvironmentID: envID,
	}, doc, pkgs)
}
