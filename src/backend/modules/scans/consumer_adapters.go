// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// NewInstallScanner builds the App Store's scan-on-install. pluginRuntime is resolved per
// call: the store is built during mounting, long before the plugin runtime loads, so a
// value captured here would be nil for the life of the process.
func NewInstallScanner(db *sql.DB, enc *encryption.Service, logger *slog.Logger, pluginRuntime func() any) scanc.InstallScanner {
	return installScanner{db: db, enc: enc, logger: logger, runtime: pluginRuntime}
}

// resolveRuntime returns the loaded plugin runtime, or nil when there is none yet. Every
// scanner engine is a plugin, and the runtime lands after the consumers are built.
func resolveRuntime(p func() any) any {
	if p == nil {
		return nil
	}
	return p()
}

// installScanner answers the App Store's scan-on-install through the default scanner.
type installScanner struct {
	db      *sql.DB
	enc     *encryption.Service
	logger  *slog.Logger
	runtime func() any
}

// ScanOnInstall scans imageRef to completion with scanner, or the default one.
func (a installScanner) ScanOnInstall(ctx context.Context, imageRef, environmentID, scanner string) (*scanc.InstallScanResult, error) {
	svc := NewService(a.db, NewConfigService(a.db, a.enc, resolveRuntime(a.runtime)), a.logger)
	scan, err := svc.StartScanSync(ctx, StartScanInput{
		ImageRef:      imageRef,
		Scanner:       scanner,
		EnvironmentID: environmentID,
	})
	if err != nil {
		return nil, err
	}

	return &scanc.InstallScanResult{
		TotalVulns:    scan.TotalVulns,
		CriticalCount: scan.CriticalCount,
		HighCount:     scan.HighCount,
		MediumCount:   scan.MediumCount,
		LowCount:      scan.LowCount,
	}, nil
}

type workflowScanner struct {
	db     *sql.DB
	enc    *encryption.Service
	logger *slog.Logger
	// runtime yields the plugin runtime. Without it the workflow
	// vulnerability-scan node resolves no scanner adapters and every
	// scan node fails, so it is resolved per call rather than captured
	// at construction.
	runtime func() any
}

// StartScan starts a scan and returns at once.
func (w workflowScanner) StartScan(ctx context.Context, input scanc.ImageScanInput) (*scanc.ImageScanResult, error) {
	scan, err := w.service().StartScan(ctx, StartScanInput{
		ImageRef:      input.ImageRef,
		Scanner:       input.Scanner,
		EnvironmentID: input.EnvironmentID,
	})
	return toWorkflowScanResult(scan), err
}

// StartScanSync runs a scan to completion.
func (w workflowScanner) StartScanSync(ctx context.Context, input scanc.ImageScanInput) (*scanc.ImageScanResult, error) {
	scan, err := w.service().StartScanSync(ctx, StartScanInput{
		ImageRef:      input.ImageRef,
		Scanner:       input.Scanner,
		EnvironmentID: input.EnvironmentID,
	})
	return toWorkflowScanResult(scan), err
}

func (w workflowScanner) service() *Service {
	return NewService(w.db, NewConfigService(w.db, w.enc, resolveRuntime(w.runtime)), w.logger)
}

func toWorkflowScanResult(scan *Scan) *scanc.ImageScanResult {
	if scan == nil {
		return nil
	}
	return &scanc.ImageScanResult{
		ID:            scan.ID,
		ImageRef:      scan.ImageRef,
		Scanner:       scan.Scanner,
		Status:        scan.Status,
		Severity:      scan.Severity,
		TotalVulns:    scan.TotalVulns,
		CriticalCount: scan.CriticalCount,
		HighCount:     scan.HighCount,
		MediumCount:   scan.MediumCount,
		LowCount:      scan.LowCount,
	}
}

// NewWorkflowScanner builds the workflow vulnerability scanner adapter.
//
// pluginRuntime may resolve to nil on a host with the plugin runtime
// disabled; scan nodes then fail with "no scanner configured", which
// is honest — there is no engine to run.
func NewWorkflowScanner(db *sql.DB, enc *encryption.Service, logger *slog.Logger, pluginRuntime func() any) scanc.ImageScanner {
	return workflowScanner{db: db, enc: enc, logger: logger, runtime: pluginRuntime}
}

// workflowSBOM answers a workflow's generate-sbom node over the SBOM service.
type workflowSBOM struct {
	db      *sql.DB
	enc     *encryption.Service
	pool    *docker.ClientPool
	logger  *slog.Logger
	runtime func() any
}

// NewWorkflowSBOM builds the adapter behind the generate-sbom node. The plugin
// runtime is resolved per call because it loads after the workflow module mounts.
func NewWorkflowSBOM(db *sql.DB, enc *encryption.Service, pool *docker.ClientPool, logger *slog.Logger, runtime func() any) scanc.SBOMGenerator {
	return workflowSBOM{db: db, enc: enc, pool: pool, logger: logger, runtime: runtime}
}

// GenerateSBOM stores an SBOM of imageRef on envID, in format or the default one.
func (w workflowSBOM) GenerateSBOM(ctx context.Context, envID, imageRef, format string) (*scanc.SBOMResult, error) {
	configs := NewConfigService(w.db, w.enc, resolveRuntime(w.runtime))
	rec, err := NewSBOMService(w.db, configs, w.pool, w.logger).Generate(ctx, envID, imageRef, format)
	if err != nil {
		return nil, fmt.Errorf("generating the SBOM: %w", err)
	}
	return &scanc.SBOMResult{
		ID: rec.ID, ImageDigest: rec.ImageDigest, ImageRef: rec.ImageRef,
		Format: rec.Format, Scanner: rec.Scanner, PackageCount: rec.PackageCount,
	}, nil
}

// BuildSBOMGenerator is what the builds module calls after a push: the new SBOM's id,
// CycloneDX from the installed scanner and SPDX from the pinned Syft image.
type BuildSBOMGenerator interface {
	GenerateSBOM(ctx context.Context, envID, imageRef string) (string, error)
	GenerateSPDX(ctx context.Context, envID, imageRef string) (string, error)
}

// buildSBOMGenerator answers the builds module's SBOMGenerator.
type buildSBOMGenerator struct {
	svc *SBOMService
}

// NewBuildSBOMGenerator hands the builds module the SBOM service, so a pushed
// image gets an SBOM without builds importing this module. runtime is the plugin
// runtime the scanner engines are reached through.
func NewBuildSBOMGenerator(db *sql.DB, enc *encryption.Service, pool *docker.ClientPool, runtime any, logger *slog.Logger) BuildSBOMGenerator {
	configs := NewConfigService(db, enc, runtime)
	return buildSBOMGenerator{svc: NewSBOMService(db, configs, pool, logger)}
}

// GenerateSBOM stores a CycloneDX SBOM of imageRef on envID and returns its id.
func (g buildSBOMGenerator) GenerateSBOM(ctx context.Context, envID, imageRef string) (string, error) {
	rec, err := g.svc.Generate(ctx, envID, imageRef, "")
	if err != nil {
		return "", fmt.Errorf("generating the SBOM: %w", err)
	}
	return rec.ID, nil
}

// GenerateSPDX stores an SPDX SBOM of imageRef on envID, made by Syft, and returns its id.
func (g buildSBOMGenerator) GenerateSPDX(ctx context.Context, envID, imageRef string) (string, error) {
	rec, err := g.svc.GenerateSPDX(ctx, envID, imageRef)
	if err != nil {
		return "", fmt.Errorf("generating the SPDX SBOM: %w", err)
	}
	return rec.ID, nil
}

// updateScanGate runs the default scanner for the runner's scan gate.
type updateScanGate struct {
	svc    *Service
	logger *slog.Logger
}

// NewUpdateScanGate builds the update runner's scan gate; runtime is the
// loaded plugin runtime, since every scanner engine is a plugin.
func NewUpdateScanGate(db *sql.DB, enc *encryption.Service, runtime any, logger *slog.Logger) scanc.GateScanner {
	return updateScanGate{svc: NewService(db, NewConfigService(db, enc, runtime), logger), logger: logger}
}

// Scan runs a fresh scan of imageRef to completion.
func (g updateScanGate) Scan(ctx context.Context, envID, imageRef string) (scanc.VulnCounts, error) {
	sc, err := g.svc.StartScanSync(ctx, StartScanInput{ImageRef: imageRef, EnvironmentID: envID})
	if err != nil {
		return scanc.VulnCounts{}, err
	}
	if sc.Status != "completed" {
		return scanc.VulnCounts{}, fmt.Errorf("scan ended %s", sc.Status)
	}
	return scanc.VulnCounts{Critical: sc.CriticalCount, High: sc.HighCount, ScanID: sc.ID}, nil
}

// Baseline returns the newest completed scan of imageRef, scanning it when there is none.
func (g updateScanGate) Baseline(ctx context.Context, envID, imageRef string) (scanc.VulnCounts, error) {
	recent, _, err := g.svc.ListByImage(ctx, imageRef, envID, 1, 10)
	if err != nil {
		return scanc.VulnCounts{}, err
	}
	for _, sc := range recent {
		if sc.Status == "completed" {
			return scanc.VulnCounts{Critical: sc.CriticalCount, High: sc.HighCount, ScanID: sc.ID}, nil
		}
	}
	return g.Scan(ctx, envID, imageRef)
}
