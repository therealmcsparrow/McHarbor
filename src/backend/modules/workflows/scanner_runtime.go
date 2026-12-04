// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	scanc "github.com/therealmcsparrow/mcharbor/core/contracts/scan"
)

// ImageScanInput contains the scan request data needed by workflow nodes.
type ImageScanInput = scanc.ImageScanInput

// ImageScanResult contains the scan fields exposed to workflow messages.
type ImageScanResult = scanc.ImageScanResult

// ImageScanner adapts vulnerability scanning into workflows without coupling
// the workflows module to the concrete scans module.
type ImageScanner = scanc.ImageScanner
