// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"context"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type plainScanner struct{}

func (plainScanner) Available(context.Context, map[string]string) bool { return true }
func (plainScanner) Test(context.Context, map[string]string) error     { return nil }
func (plainScanner) Scan(context.Context, map[string]string, string) (plugin.ScanReport, error) {
	return plugin.ScanReport{}, nil
}

type sbomScanner struct{ plainScanner }

func (sbomScanner) GenerateSBOM(context.Context, map[string]string, string, string) ([]byte, error) {
	return []byte(`{}`), nil
}

type richSBOMScanner struct{ sbomScanner }

func (richSBOMScanner) TestSteps(context.Context, map[string]string) ([]plugin.ScannerTestStep, error) {
	return nil, nil
}

func scannerSpec(key string, caps plugin.ImageScannerAdapterCapabilities) plugin.ImageScannerAdapterSpec {
	return plugin.ImageScannerAdapterSpec{ScannerType: key, Slug: "scanner-" + key, DisplayName: key, Capabilities: caps}
}

// TestScannerSBOMCapabilityContract pins the registration rule: a spec
// claiming SBOM support must implement SBOMGenerator with known formats.
func TestScannerSBOMCapabilityContract(t *testing.T) {
	cases := []struct {
		name    string
		caps    plugin.ImageScannerAdapterCapabilities
		client  plugin.ImageScannerAdapterClient
		wantErr string
	}{
		{"no claim, no generator", plugin.ImageScannerAdapterCapabilities{}, plainScanner{}, ""},
		{"no claim, generator present", plugin.ImageScannerAdapterCapabilities{}, sbomScanner{}, ""},
		{"claim with generator", plugin.ImageScannerAdapterCapabilities{SupportsSBOM: true, SBOMFormats: []string{plugin.SBOMFormatCycloneDX}}, sbomScanner{}, ""},
		{"claim without generator", plugin.ImageScannerAdapterCapabilities{SupportsSBOM: true, SBOMFormats: []string{plugin.SBOMFormatSPDX}}, plainScanner{}, "does not implement SBOMGenerator"},
		{"claim without formats", plugin.ImageScannerAdapterCapabilities{SupportsSBOM: true}, sbomScanner{}, "no SBOMFormats"},
		{"unknown format", plugin.ImageScannerAdapterCapabilities{SupportsSBOM: true, SBOMFormats: []string{"cyclonedx-xml"}}, sbomScanner{}, "unknown SBOM format"},
		{"formats without claim", plugin.ImageScannerAdapterCapabilities{SBOMFormats: []string{plugin.SBOMFormatSPDX}}, sbomScanner{}, "without SupportsSBOM"},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := newAdapterRegistry()
			err := reg.Scanner().Register(scannerSpec("s"+string(rune('a'+i)), tc.caps), tc.client)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Register: unexpected error %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Register error = %v, want it to mention %q", err, tc.wantErr)
			}
			if reg.scannerCount() != 0 {
				t.Fatalf("a refused adapter was still registered")
			}
		})
	}
}

// TestAuditedScannerKeepsSBOMGenerator guards the wrapper: the host finds
// SBOMGenerator by type assertion on the wrapped client, so losing it there
// would hide every adapter's SBOM support.
func TestAuditedScannerKeepsSBOMGenerator(t *testing.T) {
	aud := newAdapterAuditor(&audit.Logger{}, nil)
	for _, tc := range []struct {
		name     string
		inner    plugin.ImageScannerAdapterClient
		wantSBOM bool
		wantRich bool
	}{
		{"plain", plainScanner{}, false, false},
		{"sbom", sbomScanner{}, true, false},
		{"rich and sbom", richSBOMScanner{}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := wrapScannerClient(aud, "scanner-x", "x", tc.inner)
			if _, ok := wrapped.(plugin.SBOMGenerator); ok != tc.wantSBOM {
				t.Fatalf("SBOMGenerator preserved = %v, want %v", ok, tc.wantSBOM)
			}
			if _, ok := wrapped.(plugin.RicherScannerTester); ok != tc.wantRich {
				t.Fatalf("RicherScannerTester preserved = %v, want %v", ok, tc.wantRich)
			}
		})
	}
}
