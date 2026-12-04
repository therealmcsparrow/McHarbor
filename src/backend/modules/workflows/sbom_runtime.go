// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"fmt"
	"strings"

	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
)

// SBOMResult is what the generate-sbom node exposes on the message.
type SBOMResult = scanc.SBOMResult

// SBOMGenerator adapts SBOM generation into workflows without importing the
// scans module; main.go wires the concrete implementation.
type SBOMGenerator = scanc.SBOMGenerator

// SetSBOMGenerator registers the SBOM generation adapter.
func (s *Service) SetSBOMGenerator(g SBOMGenerator) {
	s.sbomGenerator = g
}

// SetSBOMGenerator propagates the SBOM adapter to workflow services.
func (ts *TriggerService) SetSBOMGenerator(g SBOMGenerator) {
	ts.service.SetSBOMGenerator(g)
	if ts.handler != nil {
		ts.handler.service.SetSBOMGenerator(g)
	}
}

// executeGenerateSBOM generates and stores the SBOM of the node's image. A
// failure takes the error port with the cause in the payload, as the scan node does.
func (s *Service) executeGenerateSBOM(ctx context.Context, node *CanvasNode, msg Msg, envID string) (string, Msg, error) {
	imageRef, _ := node.Config["image"].(string)
	imageRef = strings.TrimSpace(imageRef)
	if imageRef == "" {
		return "", nil, fmt.Errorf("image is required")
	}
	format, _ := node.Config["format"].(string)
	fail := func(reason string) (string, Msg, error) {
		out := EnsureMsgID(CloneMsg(msg))
		out["payload"] = map[string]interface{}{"image": imageRef, "error": reason}
		return "error", out, nil
	}
	if s.sbomGenerator == nil {
		s.logger.Error("workflows: SBOM generator is not configured", "image", imageRef)
		return fail("SBOM generation is unavailable")
	}
	res, err := s.sbomGenerator.GenerateSBOM(ctx, envID, imageRef, format)
	if err != nil {
		s.logger.Error("workflows: SBOM generation failed", "error", err, "image", imageRef, "envID", envID)
		return fail("SBOM generation failed")
	}
	out := EnsureMsgID(CloneMsg(msg))
	out["payload"] = map[string]interface{}{
		"id":           res.ID,
		"imageDigest":  res.ImageDigest,
		"image":        imageRef,
		"format":       res.Format,
		"scanner":      res.Scanner,
		"packageCount": res.PackageCount,
	}
	return "output", out, nil
}
