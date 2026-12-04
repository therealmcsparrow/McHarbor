// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"errors"
	"testing"

	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

const cycloneDXFixture = `{
  "bomFormat": "CycloneDX",
  "specVersion": "1.5",
  "metadata": {"component": {"type": "container", "name": "nginx:1.25"}},
  "components": [
    {"type": "container", "name": "nginx:1.25"},
    {"type": "operating-system", "name": "debian", "version": "12.5"},
    {"type": "library", "name": "openssl", "version": "3.0.11-1~deb12u2", "purl": "pkg:deb/debian/openssl@3.0.11-1~deb12u2"},
    {"type": "library", "name": "log4j-core", "version": "2.14.1", "purl": "pkg:maven/org.apache.logging.log4j/log4j-core@2.14.1",
     "components": [{"type": "library", "name": "shaded-dep", "version": "1.0", "purl": "pkg:maven/x/shaded-dep@1.0"}]},
    {"type": "library", "name": "openssl", "version": "3.0.11-1~deb12u2", "purl": "pkg:deb/debian/openssl@3.0.11-1~deb12u2"},
    {"type": "library", "name": "", "version": "1"}
  ]
}`

const spdxFixture = `{
  "spdxVersion": "SPDX-2.3",
  "packages": [
    {"name": "nginx:1.25", "primaryPackagePurpose": "CONTAINER"},
    {"name": "zlib", "versionInfo": "1.2.13", "primaryPackagePurpose": "LIBRARY",
     "externalRefs": [{"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": "pkg:apk/alpine/zlib@1.2.13"}]},
    {"name": "busybox", "versionInfo": "NOASSERTION", "primaryPackagePurpose": "LIBRARY"}
  ]
}`

func TestParseCycloneDX(t *testing.T) {
	pkgs, err := ParseSBOM(plugin.SBOMFormatCycloneDX, []byte(cycloneDXFixture))
	if err != nil {
		t.Fatalf("ParseSBOM: %v", err)
	}
	want := []SBOMPackage{
		{Name: "debian", Version: "12.5", Type: "operating-system"},
		{Name: "openssl", Version: "3.0.11-1~deb12u2", PURL: "pkg:deb/debian/openssl@3.0.11-1~deb12u2", Type: "deb"},
		{Name: "log4j-core", Version: "2.14.1", PURL: "pkg:maven/org.apache.logging.log4j/log4j-core@2.14.1", Type: "maven"},
		{Name: "shaded-dep", Version: "1.0", PURL: "pkg:maven/x/shaded-dep@1.0", Type: "maven"},
	}
	if len(pkgs) != len(want) {
		t.Fatalf("got %d packages %+v, want %d", len(pkgs), pkgs, len(want))
	}
	for i := range want {
		if pkgs[i] != want[i] {
			t.Errorf("package %d = %+v, want %+v", i, pkgs[i], want[i])
		}
	}
}

func TestParseSPDX(t *testing.T) {
	pkgs, err := ParseSBOM(plugin.SBOMFormatSPDX, []byte(spdxFixture))
	if err != nil {
		t.Fatalf("ParseSBOM: %v", err)
	}
	want := []SBOMPackage{
		{Name: "zlib", Version: "1.2.13", PURL: "pkg:apk/alpine/zlib@1.2.13", Type: "apk"},
		{Name: "busybox", Version: "", Type: "library"},
	}
	if len(pkgs) != len(want) {
		t.Fatalf("got %d packages %+v, want %d", len(pkgs), pkgs, len(want))
	}
	for i := range want {
		if pkgs[i] != want[i] {
			t.Errorf("package %d = %+v, want %+v", i, pkgs[i], want[i])
		}
	}
}

func TestParseSBOMRejectsTheWrongShape(t *testing.T) {
	for _, tc := range []struct{ format, doc string }{
		{plugin.SBOMFormatCycloneDX, spdxFixture},
		{plugin.SBOMFormatSPDX, cycloneDXFixture},
		{plugin.SBOMFormatCycloneDX, `not json`},
		{"cyclonedx-xml", cycloneDXFixture},
	} {
		if _, err := ParseSBOM(tc.format, []byte(tc.doc)); !errors.Is(err, ErrSBOMMalformed) {
			t.Errorf("ParseSBOM(%s) error = %v, want ErrSBOMMalformed", tc.format, err)
		}
	}
}

func TestNormalizeSBOMFormat(t *testing.T) {
	for in, want := range map[string]string{"": plugin.SBOMFormatCycloneDX, "CycloneDX": plugin.SBOMFormatCycloneDX, "spdx": plugin.SBOMFormatSPDX, "spdx-json": plugin.SBOMFormatSPDX} {
		got, err := NormalizeSBOMFormat(in)
		if err != nil || got != want {
			t.Errorf("NormalizeSBOMFormat(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeSBOMFormat("xml"); !errors.Is(err, ErrSBOMFormatInvalid) {
		t.Errorf("xml accepted: %v", err)
	}
}
