// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

// maxSBOMPackages bounds how many package rows one document may add. A
// distroless image has dozens and a fat Java image a few thousand; a
// document past this is either hostile or broken, and either way fleet
// search is better served by refusing it than by a million-row insert.
const maxSBOMPackages = 50000

// ErrSBOMMalformed is returned when a document is not the JSON shape its
// format names. Callers map it to the parse-failed code.
var ErrSBOMMalformed = errors.New("scans: SBOM document is malformed")

// ErrSBOMTooManyPackages is returned when a document lists more than
// maxSBOMPackages packages.
var ErrSBOMTooManyPackages = errors.New("scans: SBOM lists too many packages")

// SBOMPackage is one normalised package row, the shape `sbom_packages`
// stores and fleet search returns, whatever format it came from.
type SBOMPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	PURL    string `json:"purl"`
	Type    string `json:"type"`
}

type cdxComponent struct {
	Type       string         `json:"type"`
	Name       string         `json:"name"`
	Version    string         `json:"version"`
	PURL       string         `json:"purl"`
	Components []cdxComponent `json:"components"`
}

type cdxDocument struct {
	BOMFormat  string         `json:"bomFormat"`
	Components []cdxComponent `json:"components"`
}

type spdxExternalRef struct {
	ReferenceType    string `json:"referenceType"`
	ReferenceLocator string `json:"referenceLocator"`
}

type spdxPackage struct {
	Name                  string            `json:"name"`
	VersionInfo           string            `json:"versionInfo"`
	PrimaryPackagePurpose string            `json:"primaryPackagePurpose"`
	ExternalRefs          []spdxExternalRef `json:"externalRefs"`
}

type spdxDocument struct {
	SPDXVersion string        `json:"spdxVersion"`
	Packages    []spdxPackage `json:"packages"`
}

// ParseSBOM extracts the package list from a CycloneDX or SPDX JSON
// document. The image itself is skipped: it is the subject of the SBOM,
// not a package an operator would search the fleet for.
func ParseSBOM(format string, doc []byte) ([]SBOMPackage, error) {
	switch format {
	case plugin.SBOMFormatCycloneDX:
		return parseCycloneDX(doc)
	case plugin.SBOMFormatSPDX:
		return parseSPDX(doc)
	default:
		return nil, fmt.Errorf("%w: unknown format %q", ErrSBOMMalformed, format)
	}
}

func parseCycloneDX(doc []byte) ([]SBOMPackage, error) {
	var d cdxDocument
	if err := json.Unmarshal(doc, &d); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSBOMMalformed, err)
	}
	if !strings.EqualFold(d.BOMFormat, "CycloneDX") {
		return nil, fmt.Errorf("%w: bomFormat is %q", ErrSBOMMalformed, d.BOMFormat)
	}
	c := newPackageCollector()
	var walk func([]cdxComponent, int) error
	walk = func(list []cdxComponent, depth int) error {
		// Nesting deeper than this is not a real image; it bounds recursion.
		if depth > 32 {
			return nil
		}
		for _, comp := range list {
			if !strings.EqualFold(comp.Type, "container") {
				if err := c.add(comp.Name, comp.Version, comp.PURL, comp.Type); err != nil {
					return err
				}
			}
			if err := walk(comp.Components, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(d.Components, 0); err != nil {
		return nil, err
	}
	return c.out, nil
}

func parseSPDX(doc []byte) ([]SBOMPackage, error) {
	var d spdxDocument
	if err := json.Unmarshal(doc, &d); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSBOMMalformed, err)
	}
	if !strings.HasPrefix(d.SPDXVersion, "SPDX-") {
		return nil, fmt.Errorf("%w: spdxVersion is %q", ErrSBOMMalformed, d.SPDXVersion)
	}
	c := newPackageCollector()
	for _, p := range d.Packages {
		if strings.EqualFold(p.PrimaryPackagePurpose, "CONTAINER") {
			continue
		}
		purl := ""
		for _, ref := range p.ExternalRefs {
			if strings.EqualFold(ref.ReferenceType, "purl") {
				purl = ref.ReferenceLocator
				break
			}
		}
		if err := c.add(p.Name, p.VersionInfo, purl, strings.ToLower(p.PrimaryPackagePurpose)); err != nil {
			return nil, err
		}
	}
	return c.out, nil
}

type packageCollector struct {
	seen map[string]bool
	out  []SBOMPackage
}

func newPackageCollector() *packageCollector {
	return &packageCollector{seen: map[string]bool{}, out: []SBOMPackage{}}
}

// add records one package once. The purl's ecosystem ("deb", "npm") wins
// over the format's own type field, because it is what an operator means
// by type and it reads the same in both formats.
func (c *packageCollector) add(name, version, purl, fallbackType string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if strings.EqualFold(version, "NOASSERTION") {
		version = ""
	}
	pkgType := purlType(purl)
	if pkgType == "" {
		pkgType = strings.ToLower(strings.TrimSpace(fallbackType))
	}
	key := name + "\x00" + version + "\x00" + purl
	if c.seen[key] {
		return nil
	}
	if len(c.out) >= maxSBOMPackages {
		return ErrSBOMTooManyPackages
	}
	c.seen[key] = true
	c.out = append(c.out, SBOMPackage{Name: name, Version: strings.TrimSpace(version), PURL: purl, Type: pkgType})
	return nil
}

// purlType returns the ecosystem segment of "pkg:<type>/…", or "".
func purlType(purl string) string {
	rest, ok := strings.CutPrefix(purl, "pkg:")
	if !ok {
		return ""
	}
	if idx := strings.IndexByte(rest, '/'); idx > 0 {
		return strings.ToLower(rest[:idx])
	}
	return ""
}

// sbomFormats returns the adapter's declared formats, never nil, so the
// JSON field is always an array.
func sbomFormats(spec plugin.ImageScannerAdapterSpec) []string {
	if !spec.Capabilities.SupportsSBOM || len(spec.Capabilities.SBOMFormats) == 0 {
		return []string{}
	}
	return slices.Clone(spec.Capabilities.SBOMFormats)
}
