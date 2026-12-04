// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package scan is the contract image scans and SBOMs are run through: the scans module
// answers workflows, the App Store and the update runner, none of which imports it.
//
// Layer: platform.
package scan

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ImageScanInput is a workflow node's scan request.
type ImageScanInput struct {
	ImageRef      string
	Scanner       string
	EnvironmentID string
}

// ImageScanResult is the scan fields exposed to workflow messages.
type ImageScanResult struct {
	ID            string
	ImageRef      string
	Scanner       string
	Status        string
	Severity      string
	TotalVulns    int
	CriticalCount int
	HighCount     int
	MediumCount   int
	LowCount      int
}

// ImageScanner runs a vulnerability scan for a workflow node, in the background or to completion.
type ImageScanner interface {
	StartScan(ctx context.Context, input ImageScanInput) (*ImageScanResult, error)
	StartScanSync(ctx context.Context, input ImageScanInput) (*ImageScanResult, error)
}

// SBOMResult is the stored SBOM a workflow's generate-sbom node reports.
type SBOMResult struct {
	ID           string
	ImageDigest  string
	ImageRef     string
	Format       string
	Scanner      string
	PackageCount int
}

// SBOMGenerator stores an SBOM of an image for a workflow node, in format or the default one.
type SBOMGenerator interface {
	GenerateSBOM(ctx context.Context, envID, imageRef, format string) (*SBOMResult, error)
}

// InstallScanResult is the vulnerability counts an App Store install is judged on.
type InstallScanResult struct {
	TotalVulns    int
	CriticalCount int
	HighCount     int
	MediumCount   int
	LowCount      int
}

// InstallScanner scans an app's image before the App Store installs it.
type InstallScanner interface {
	ScanOnInstall(ctx context.Context, imageRef, environmentID, scanner string) (*InstallScanResult, error)
}

// VulnCounts is what the update runner's scan gate compares.
type VulnCounts struct {
	Critical int    `json:"critical"`
	High     int    `json:"high"`
	ScanID   string `json:"scanId,omitempty"`
}

// GateScanner is the update runner's scan gate.
type GateScanner interface {
	// Scan runs a fresh scan of imageRef.
	Scan(ctx context.Context, envID, imageRef string) (VulnCounts, error)
	// Baseline returns the newest completed scan of imageRef, scanning it when
	// there is none, so a gate always compares against something real.
	Baseline(ctx context.Context, envID, imageRef string) (VulnCounts, error)
}

// Key names the workflow image scanner in a module plan; main.go builds it from the scans module.
var Key = module.NewKey[ImageScanner]("scan.images")
