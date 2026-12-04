// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"
)

func integrityDoc(text string) *Document {
	sec := section(Tactical, "Findings")
	sec.Blocks = append(sec.Blocks, para(text))
	return &Document{
		Meta: Meta{
			Title: "Integrity", ReportType: "test", Organisation: "Org", Environment: "prod",
			PeriodStart: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), PeriodEnd: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
			GeneratedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Classification: "Internal", Product: "McHarbor", Version: "2026.11.03",
		},
		Sections: []Section{sec},
	}
}

var pdfIntegrity = regexp.MustCompile(`/McHarborContentSHA256 <FEFF([0-9A-Fa-f]+)>`)

// pdfMarker reads the digest back out of a PDF's Info dictionary.
func pdfMarker(t *testing.T, pdfBytes []byte) string {
	t.Helper()
	m := pdfIntegrity.FindSubmatch(pdfBytes)
	if m == nil {
		t.Fatal("the PDF carries no integrity marker")
	}
	raw, err := hex.DecodeString(string(m[1]))
	if err != nil || len(raw) < 2 {
		t.Fatalf("marker is not hex: %v", err)
	}
	var b strings.Builder
	for i := 0; i+1 < len(raw); i += 2 {
		b.WriteRune(rune(uint16(raw[i])<<8 | uint16(raw[i+1])))
	}
	return b.String()
}

func docxMarker(t *testing.T, docxBytes []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "docProps/core.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		body, _ := io.ReadAll(rc)
		m := regexp.MustCompile(`<dc:identifier>([^<]+)</dc:identifier>`).FindSubmatch(body)
		if m == nil {
			t.Fatal("core.xml carries no dc:identifier")
		}
		return string(m[1])
	}
	t.Fatal("no docProps/core.xml")
	return ""
}

func TestExportedPDFCarriesTheDocumentDigest(t *testing.T) {
	a, err := loadAssets()
	if err != nil {
		t.Fatal(err)
	}
	d := integrityDoc("all good")
	want, err := contentDigest(d)
	if err != nil {
		t.Fatal(err)
	}
	out, err := renderPDF(d, a, pageA4)
	if err != nil {
		t.Fatal(err)
	}
	if got := pdfMarker(t, out); got != want {
		t.Fatalf("PDF marker = %q, want %q", got, want)
	}
	other, _ := contentDigest(integrityDoc("tampered"))
	if other == want {
		t.Fatal("a different document must have a different digest")
	}
}

func TestExportedDOCXCarriesTheDocumentDigest(t *testing.T) {
	a, err := loadAssets()
	if err != nil {
		t.Fatal(err)
	}
	d := integrityDoc("all good")
	want, _ := contentDigest(d)
	out, err := renderDOCX(d, a, pageA4)
	if err != nil {
		t.Fatal(err)
	}
	if got := docxMarker(t, out); got != want {
		t.Fatalf("DOCX marker = %q, want %q", got, want)
	}
}

func TestDigestIsPlainSHA256OfTheDocumentJSON(t *testing.T) {
	d := integrityDoc("x")
	got, _ := contentDigest(d)
	if !strings.HasPrefix(got, "sha256:") || len(got) != len("sha256:")+64 {
		t.Fatalf("digest = %q", got)
	}
	if again, _ := contentDigest(d); again != got {
		t.Fatal("the digest must be stable for the same document")
	}
}
