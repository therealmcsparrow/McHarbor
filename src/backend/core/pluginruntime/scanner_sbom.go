// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// validateScannerSBOM holds a scanner registration to its SBOM claim: a
// spec declaring SupportsSBOM must implement SBOMGenerator and list at
// least one known format, and a spec listing formats must declare support.
// Refusing at load beats an image page offering a button that 500s.
func validateScannerSBOM(spec plugin.ImageScannerAdapterSpec, client plugin.ImageScannerAdapterClient) error {
	caps := spec.Capabilities
	if !caps.SupportsSBOM {
		if len(caps.SBOMFormats) > 0 {
			return fmt.Errorf("scanner adapter %s: SBOMFormats set without SupportsSBOM", spec.ScannerType)
		}
		return nil
	}
	if _, ok := client.(plugin.SBOMGenerator); !ok {
		return fmt.Errorf("scanner adapter %s: declares SupportsSBOM but does not implement SBOMGenerator", spec.ScannerType)
	}
	if len(caps.SBOMFormats) == 0 {
		return fmt.Errorf("scanner adapter %s: declares SupportsSBOM with no SBOMFormats", spec.ScannerType)
	}
	for _, f := range caps.SBOMFormats {
		if f != plugin.SBOMFormatCycloneDX && f != plugin.SBOMFormatSPDX {
			return fmt.Errorf("scanner adapter %s: unknown SBOM format %q", spec.ScannerType, f)
		}
	}
	return nil
}
