// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"fmt"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// SBOMGenerator produces and stores the SBOM of an image on an environment and
// returns the stored record's id; the scans module answers it
// (scans.NewBuildSBOMGenerator), and builds never imports it.
type SBOMGenerator interface {
	GenerateSBOM(ctx context.Context, envID, imageRef string) (id string, err error)
}

// SPDXGenerator produces and stores the SPDX document of an image on an environment with
// the digest-pinned Syft image (scans.NewBuildSBOMGenerator answers both), because the
// CycloneDX scanner may not write SPDX at all.
type SPDXGenerator interface {
	GenerateSPDX(ctx context.Context, envID, imageRef string) (id string, err error)
}

// StackRef names a managed stack by environment and name.
type StackRef = stacksc.Ref

// StackRedeployer finds and redeploys the stacks that use a built image;
// the stacks module answers it, with the RBAC service, through the stacks contract.
// CanRedeploy is asked per stack for the definition's creator, by user id, so a
// build never redeploys a stack its author could not redeploy by hand.
type StackRedeployer = stacksc.BuildRedeployer

// ErrCreatorUnavailable is CanRedeploy's answer when the definition's creator was
// deleted or deactivated: the redeploy has nobody to act as, which the run records.
var ErrCreatorUnavailable = stacksc.ErrCreatorUnavailable

// PostBuild carries the adapters for the steps after a push. Mount wires them
// before the scheduler starts, so no scheduled run can see them half-set.
type PostBuild struct {
	SBOM       SBOMGenerator
	SPDX       SPDXGenerator
	Redeployer StackRedeployer
}

// Redeploy outcome statuses.
const (
	RedeployDone    = "redeployed"
	RedeploySkipped = "skipped"
	RedeployFailed  = "failed"
)

// Redeploy skip reasons, stable keys the UI and CLI can translate.
const (
	ReasonNotPermitted = "not_permitted"
	ReasonCheckFailed  = "permission_check_failed"
	// ReasonCreatorUnavailable: the definition's creator was deleted or
	// deactivated, so nobody's stacks.manage can authorise the redeploy.
	ReasonCreatorUnavailable = "creator_unavailable"
)

// RedeployOutcome is what happened to one stack after a build.
type RedeployOutcome struct {
	EnvironmentID string `json:"environmentId"`
	Stack         string `json:"stack"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
}

// usePostBuild wires the adapters; without an SBOM generator a build records no
// SBOM, and without a redeployer the redeploy option is recorded as skipped.
func (s *Service) usePostBuild(p PostBuild) {
	s.sbom, s.spdx, s.redeployer = p.SBOM, p.SPDX, p.Redeployer
}

// afterPush runs the steps that follow a successful push. Neither may fail the
// build: the image is already in the registry.
func (s *Service) afterPush(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog) {
	s.generateSBOM(ctx, d, run, logbuf)
	s.generateSPDX(ctx, d, run, logbuf)
	if d.RedeployStacks {
		s.redeployStacks(ctx, d, run, logbuf)
	}
}

func (s *Service) generateSBOM(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog) {
	if s.sbom == nil || len(run.ImageRefs) == 0 {
		return
	}
	id, err := s.sbom.GenerateSBOM(ctx, d.BuilderEnvironmentID, run.ImageRefs[0])
	if err != nil {
		run.SBOMError = redact.ErrorDetail(logbuf.redact(err.Error()))
		logbuf.printf("SBOM not generated: %s", run.SBOMError)
		return
	}
	run.SBOMID = id
	logbuf.printf("SBOM stored for %s", run.ImageRefs[0])
}

func (s *Service) generateSPDX(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog) {
	if s.spdx == nil || len(run.ImageRefs) == 0 {
		return
	}
	id, err := s.spdx.GenerateSPDX(ctx, d.BuilderEnvironmentID, run.ImageRefs[0])
	if err != nil {
		run.SPDXSBOMError = redact.ErrorDetail(logbuf.redact(err.Error()))
		logbuf.printf("SPDX SBOM not generated: %s", run.SPDXSBOMError)
		return
	}
	run.SPDXSBOMID = id
	logbuf.printf("SPDX SBOM stored for %s", run.ImageRefs[0])
}

func (s *Service) redeployStacks(ctx context.Context, d *storedDefinition, run *Run, logbuf *runLog) {
	if s.redeployer == nil {
		logbuf.printf("Stack redeploy is on, but this server has no stack redeployer.")
		return
	}
	refs, err := s.redeployer.StacksUsingImage(ctx, d.Repository)
	if err != nil {
		s.logger.Warn("builds: finding stacks that use the image failed", "definition", d.ID, "error", err)
		logbuf.printf("Stack redeploy skipped: %s", logbuf.redact(err.Error()))
		return
	}
	for _, ref := range refs {
		out := RedeployOutcome{EnvironmentID: ref.EnvironmentID, Stack: ref.Name}
		ok, err := false, ErrCreatorUnavailable
		if d.creatorID != "" {
			ok, err = s.redeployer.CanRedeploy(ctx, d.creatorID, ref)
		}
		switch {
		case errors.Is(err, ErrCreatorUnavailable):
			s.logger.Warn("builds: the definition's creator is gone, so the redeploy has no one to act as", "definition", d.ID, "stack", ref.Name)
			out.Status, out.Reason = RedeploySkipped, ReasonCreatorUnavailable
		case err != nil:
			s.logger.Warn("builds: checking stacks.manage for a redeploy failed", "definition", d.ID, "stack", ref.Name, "error", err)
			out.Status, out.Reason = RedeploySkipped, ReasonCheckFailed
		case !ok:
			out.Status, out.Reason = RedeploySkipped, ReasonNotPermitted
		default:
			if err := s.redeployer.Redeploy(ctx, ref); err != nil {
				out.Status, out.Reason = RedeployFailed, logbuf.redact(err.Error())
			} else {
				out.Status = RedeployDone
			}
		}
		logbuf.printf("Stack %s: %s", ref.Name, describeOutcome(out))
		run.Redeploys = append(run.Redeploys, out)
	}
}

func describeOutcome(o RedeployOutcome) string {
	if o.Reason == "" {
		return o.Status
	}
	return fmt.Sprintf("%s (%s)", o.Status, o.Reason)
}
