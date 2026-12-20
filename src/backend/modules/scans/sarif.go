// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strings"
	"unicode"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const (
	// sarifSchemaURI is the schema the document declares, which GitHub code scanning also checks.
	sarifSchemaURI = "https://json.schemastore.org/sarif-2.1.0.json"
	// sarifVersion is the only SARIF version this export writes.
	sarifVersion = "2.1.0"
	// sarifBaseID is the uriBaseId GitHub code scanning resolves artifact paths against.
	sarifBaseID = "%SRCROOT%"
	// sarifFingerprintKey names the partialFingerprints entry that keeps an alert's identity across uploads.
	sarifFingerprintKey = "mcharborFinding/v1"
)

// sarifMaxFindings bounds one export to what GitHub code scanning accepts per run (25,000 results);
// a scan with more findings is cut at this many, worst first, and the run says so. A variable so a test can lower it.
var sarifMaxFindings = 25000

// SARIFLog is the root of a SARIF 2.1.0 document.
type SARIFLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []SARIFRun `json:"runs"`
}

// SARIFRun is one tool execution; McHarbor writes one run per scan.
type SARIFRun struct {
	Tool       SARIFTool       `json:"tool"`
	Results    []SARIFResult   `json:"results"`
	Properties map[string]any  `json:"properties,omitempty"`
	Artifacts  []SARIFArtifact `json:"artifacts,omitempty"`
}

// SARIFTool names the analysis tool.
type SARIFTool struct {
	Driver SARIFDriver `json:"driver"`
}

// SARIFDriver describes the scanner and holds the rules its results refer to.
type SARIFDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri,omitempty"`
	Rules          []SARIFRule `json:"rules"`
}

// SARIFRule is one vulnerability id, shared by every result that reports it.
type SARIFRule struct {
	ID               string         `json:"id"`
	Name             string         `json:"name,omitempty"`
	ShortDescription SARIFText      `json:"shortDescription"`
	FullDescription  *SARIFText     `json:"fullDescription,omitempty"`
	HelpURI          string         `json:"helpUri,omitempty"`
	DefaultConfig    SARIFRuleLevel `json:"defaultConfiguration"`
	Properties       map[string]any `json:"properties,omitempty"`
}

// SARIFRuleLevel is a rule's default level.
type SARIFRuleLevel struct {
	Level string `json:"level"`
}

// SARIFText is a plain message string.
type SARIFText struct {
	Text string `json:"text"`
}

// SARIFResult is one finding.
type SARIFResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   SARIFText       `json:"message"`
	Locations []SARIFLocation `json:"locations"`
	// PartialFingerprints keep an alert's identity across uploads, so GitHub does not reopen it on every run.
	PartialFingerprints map[string]string `json:"partialFingerprints"`
	Properties          map[string]any    `json:"properties,omitempty"`
}

// SARIFLocation places a finding on the image and the package that carries it.
type SARIFLocation struct {
	Physical SARIFPhysical  `json:"physicalLocation"`
	Logical  []SARIFLogical `json:"logicalLocations,omitempty"`
}

// SARIFPhysical names the scanned artifact.
type SARIFPhysical struct {
	Artifact SARIFArtifactRef `json:"artifactLocation"`
	Region   SARIFRegion      `json:"region"`
}

// SARIFRegion is the place inside the artifact; an image has no lines, so it is always line 1.
type SARIFRegion struct {
	StartLine int `json:"startLine"`
}

// SARIFArtifactRef is a URI reference to an artifact.
type SARIFArtifactRef struct {
	URI       string `json:"uri"`
	URIBaseID string `json:"uriBaseId,omitempty"`
}

// SARIFLogical is a named code element, here an installed package.
type SARIFLogical struct {
	Name               string `json:"name"`
	FullyQualifiedName string `json:"fullyQualifiedName,omitempty"`
	Kind               string `json:"kind,omitempty"`
}

// SARIFArtifact describes the scanned image.
type SARIFArtifact struct {
	Location SARIFArtifactRef `json:"location"`
}

// sarifLevel maps a vulnerability severity onto the SARIF result level.
func sarifLevel(severity string) string {
	switch strings.ToLower(severity) {
	case "critical", "high":
		return "error"
	case "medium":
		return "warning"
	default:
		return "note"
	}
}

// sarifSecuritySeverity is the 0-10 score GitHub code scanning sorts security alerts by.
func sarifSecuritySeverity(severity string) string {
	switch strings.ToLower(severity) {
	case "critical":
		return "9.5"
	case "high":
		return "8.0"
	case "medium":
		return "5.5"
	case "low":
		return "3.0"
	default:
		return "1.0"
	}
}

// imageRepository is the image reference without its tag or digest, so an alert keeps its location
// when the image is retagged or rebuilt. A colon inside the registry host and port is not a tag.
func imageRepository(ref string) string {
	if i := strings.Index(ref, "@"); i >= 0 {
		ref = ref[:i]
	}
	slash := strings.LastIndex(ref, "/")
	if colon := strings.LastIndex(ref, ":"); colon > slash {
		ref = ref[:colon]
	}
	return ref
}

// sarifFingerprint is stable for one advisory on one package of one image repository, whatever the tag or scan.
func sarifFingerprint(vulnID, pkg, repository string) string {
	sum := sha256.Sum256([]byte(vulnID + "\x00" + pkg + "\x00" + repository))
	return hex.EncodeToString(sum[:16])
}

// sarifMaxHelpURI bounds a reference link; an advisory page address is never near it.
const sarifMaxHelpURI = 2048

// sarifInternalSuffixes are host name endings that only resolve on a private network.
var sarifInternalSuffixes = []string{".localhost", ".local", ".internal", ".lan", ".home", ".corp", ".intranet", ".home.arpa"}

// sarifHelpURI keeps a reference link only when it is an absolute http or https URL to a public
// DNS name, since the link goes to whoever reads the report. A link with credentials in it, an IP
// literal, a single-label or private-network host, or control characters is dropped: a scanner
// feed is not trusted to point a reader's browser at an internal address.
func sarifHelpURI(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > sarifMaxHelpURI || strings.ContainsFunc(raw, unicode.IsControl) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || !publicHostName(u.Hostname()) {
		return ""
	}
	return u.String()
}

// publicHostName reports whether host is a dotted DNS name that is not an IP literal or a name
// that only a private network resolves.
func publicHostName(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return false
	}
	for _, suffix := range sarifInternalSuffixes {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

// BuildSARIF turns a scan and its findings into a SARIF 2.1.0 document. total is how many findings the
// scan holds; when it exceeds len(vulns) the run records that it was cut.
func BuildSARIF(scan Scan, vulns []Vulnerability, total int) SARIFLog {
	repository := imageRepository(scan.ImageRef)
	driver := SARIFDriver{Name: "McHarbor (" + scan.Scanner + ")", Rules: []SARIFRule{}}
	results := make([]SARIFResult, 0, len(vulns))
	seen := map[string]bool{}
	for _, v := range vulns {
		level := sarifLevel(v.Severity)
		if !seen[v.VulnID] {
			seen[v.VulnID] = true
			title := v.Title
			if title == "" {
				title = v.VulnID
			}
			rule := SARIFRule{
				ID: v.VulnID, Name: v.VulnID, ShortDescription: SARIFText{Text: title}, HelpURI: sarifHelpURI(v.URL),
				DefaultConfig: SARIFRuleLevel{Level: level},
				Properties:    map[string]any{"tags": []string{"security", "vulnerability"}, "security-severity": sarifSecuritySeverity(v.Severity)},
			}
			if v.Description != "" {
				rule.FullDescription = &SARIFText{Text: v.Description}
			}
			driver.Rules = append(driver.Rules, rule)
		}
		msg := fmt.Sprintf("%s in %s %s (%s)", v.VulnID, v.PkgName, v.PkgVersion, strings.ToLower(v.Severity))
		if v.FixedVersion != "" {
			msg += "; fixed in " + v.FixedVersion
		}
		results = append(results, SARIFResult{
			RuleID: v.VulnID, Level: level, Message: SARIFText{Text: msg},
			Locations: []SARIFLocation{{
				Physical: SARIFPhysical{
					Artifact: SARIFArtifactRef{URI: repository, URIBaseID: sarifBaseID},
					Region:   SARIFRegion{StartLine: 1},
				},
				Logical: []SARIFLogical{{Name: v.PkgName, FullyQualifiedName: v.PkgName + "@" + v.PkgVersion, Kind: "package"}},
			}},
			PartialFingerprints: map[string]string{sarifFingerprintKey: sarifFingerprint(v.VulnID, v.PkgName, repository)},
			Properties: map[string]any{
				"severity": strings.ToLower(v.Severity), "packageName": v.PkgName, "packageVersion": v.PkgVersion, "fixedVersion": v.FixedVersion,
			},
		})
	}
	props := map[string]any{"scanId": scan.ID, "imageRef": scan.ImageRef, "scanner": scan.Scanner, "completedAt": scan.CompletedAt}
	if total > len(vulns) {
		props["truncated"] = true
		props["totalFindings"] = total
		props["omittedFindings"] = total - len(vulns)
		props["truncationNote"] = fmt.Sprintf("Only the %d most severe of %d findings are included; the rest are in McHarbor.", len(vulns), total)
	}
	return SARIFLog{Schema: sarifSchemaURI, Version: sarifVersion, Runs: []SARIFRun{{
		Tool: SARIFTool{Driver: driver}, Results: results,
		Artifacts:  []SARIFArtifact{{Location: SARIFArtifactRef{URI: repository, URIBaseID: sarifBaseID}}},
		Properties: props,
	}}}
}

// SARIF returns the scan as a SARIF 2.1.0 document, or found=false when the scan does not exist.
func (s *Service) SARIF(ctx context.Context, scanID string) (SARIFLog, bool, error) {
	scan, err := s.ByID(ctx, scanID)
	if err != nil {
		return SARIFLog{}, false, err
	}
	if scan == nil {
		return SARIFLog{}, false, nil
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scan_vulnerabilities WHERE scan_id = ?`, scanID).Scan(&total); err != nil {
		return SARIFLog{}, false, fmt.Errorf("counting findings of scan %s: %w", scanID, err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, scan_id, vuln_id, pkg_name, pkg_version, fixed_version, severity, title, description, url
		 FROM scan_vulnerabilities WHERE scan_id = ? ORDER BY
		 CASE severity WHEN 'critical' THEN 1 WHEN 'high' THEN 2 WHEN 'medium' THEN 3 WHEN 'low' THEN 4 ELSE 5 END, vuln_id
		 LIMIT ?`, scanID, sarifMaxFindings)
	if err != nil {
		return SARIFLog{}, false, fmt.Errorf("listing findings of scan %s: %w", scanID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var vulns []Vulnerability
	for rows.Next() { // bounded by the LIMIT in the query
		v, err := scanVulnRow(rows)
		if err != nil {
			return SARIFLog{}, false, fmt.Errorf("scanning finding row: %w", err)
		}
		vulns = append(vulns, v)
	}
	if err := rows.Err(); err != nil {
		return SARIFLog{}, false, fmt.Errorf("iterating finding rows: %w", err)
	}
	return BuildSARIF(*scan, vulns, total), true, nil
}
