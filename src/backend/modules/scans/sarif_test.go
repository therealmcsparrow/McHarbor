// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSARIFHasTheShapeCodeScanningReads(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "registry.test/app:1.2", "env-a", time.Now(),
		seedVuln{"CVE-1", "openssl", "critical", "3.0.12"},
		seedVuln{"CVE-2", "zlib", "medium", ""},
		seedVuln{"CVE-3", "curl", "low", "8.5.0"},
		// The same advisory in a second package must share one rule.
		seedVuln{"CVE-1", "libssl", "critical", "3.0.12"})

	doc, found, err := svc.SARIF(context.Background(), "s1")
	if err != nil || !found {
		t.Fatalf("SARIF: found=%v err=%v", found, err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Schema  string `json:"$schema"`
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID               string                 `json:"id"`
						DefaultConfig    struct{ Level string } `json:"defaultConfiguration"`
						ShortDescription struct{ Text string }  `json:"shortDescription"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string                `json:"ruleId"`
				Level     string                `json:"level"`
				Message   struct{ Text string } `json:"message"`
				Locations []struct {
					Physical struct {
						Artifact struct{ URI string } `json:"artifactLocation"`
					} `json:"physicalLocation"`
					Logical []struct{ Name string } `json:"logicalLocations"`
				} `json:"locations"`
				Properties map[string]any `json:"properties"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("the document does not decode: %v\n%s", err, raw)
	}
	if got.Version != "2.1.0" {
		t.Errorf("version = %q, want 2.1.0", got.Version)
	}
	if got.Schema == "" {
		t.Error("the $schema URI is missing")
	}
	if len(got.Runs) != 1 {
		t.Fatalf("one run per scan, got %d", len(got.Runs))
	}
	run := got.Runs[0]
	if run.Tool.Driver.Name == "" {
		t.Error("tool.driver.name is required by SARIF")
	}
	if len(run.Tool.Driver.Rules) != 3 {
		t.Fatalf("rules = %d, want one per distinct vulnerability id (3)", len(run.Tool.Driver.Rules))
	}
	if len(run.Results) != 4 {
		t.Fatalf("results = %d, want one per finding (4)", len(run.Results))
	}
	levels := map[string]string{}
	for _, r := range run.Results {
		if r.RuleID == "" || r.Level == "" || r.Message.Text == "" {
			t.Errorf("a result lacks ruleId, level or message: %+v", r)
		}
		if len(r.Locations) != 1 || r.Locations[0].Physical.Artifact.URI != "registry.test/app" {
			t.Errorf("a result must point at the image reference: %+v", r.Locations)
		}
		if len(r.Locations[0].Logical) == 0 || r.Locations[0].Logical[0].Name == "" {
			t.Errorf("a result must name the package: %+v", r.Locations)
		}
		levels[r.RuleID] = r.Level
	}
	want := map[string]string{"CVE-1": "error", "CVE-2": "warning", "CVE-3": "note"}
	for id, lvl := range want {
		if levels[id] != lvl {
			t.Errorf("%s level = %q, want %q", id, levels[id], lvl)
		}
	}
	var fixed, unfixed int
	for _, r := range run.Results {
		if r.RuleID == "CVE-3" && r.Properties["fixedVersion"] != "8.5.0" {
			t.Errorf("fixedVersion must ride in properties: %+v", r.Properties)
		}
		if v, _ := r.Properties["fixedVersion"].(string); v == "" {
			unfixed++
		} else {
			fixed++
		}
	}
	if fixed != 3 || unfixed != 1 {
		t.Errorf("fixedVersion counts = %d fixed, %d without, want 3 and 1", fixed, unfixed)
	}
}

func sarifJSON(t *testing.T, doc SARIFLog) map[string]any {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func firstResult(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	run := doc["runs"].([]any)[0].(map[string]any)
	return run["results"].([]any)[0].(map[string]any)
}

func TestSARIFLocationIsTheImageRepositoryOnLineOne(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "localhost:5000/team/app:1.2@sha256:abc", "env-a", time.Now(), seedVuln{"CVE-1", "openssl", "high", ""})
	doc, _, err := svc.SARIF(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	loc := firstResult(t, sarifJSON(t, doc))["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)
	art := loc["artifactLocation"].(map[string]any)
	if art["uri"] != "localhost:5000/team/app" {
		t.Errorf("uri = %v, want the repository without tag, digest or the registry port stripped", art["uri"])
	}
	if art["uriBaseId"] != "%SRCROOT%" {
		t.Errorf("uriBaseId = %v", art["uriBaseId"])
	}
	if loc["region"].(map[string]any)["startLine"] != float64(1) {
		t.Errorf("region = %v, want startLine 1", loc["region"])
	}
}

func TestSARIFFingerprintIsStableAcrossUploadsAndTagsButNotAcrossPackages(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "a", "app:1", "env-a", time.Now(), seedVuln{"CVE-1", "openssl", "high", ""}, seedVuln{"CVE-1", "libssl", "high", ""})
	seedScan(t, database, "b", "app:2", "env-a", time.Now().Add(time.Hour), seedVuln{"CVE-1", "openssl", "high", ""})
	fp := func(id string, n int) string {
		doc, _, err := svc.SARIF(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		r := sarifJSON(t, doc)["runs"].([]any)[0].(map[string]any)["results"].([]any)[n].(map[string]any)
		return r["partialFingerprints"].(map[string]any)["mcharborFinding/v1"].(string)
	}
	again := fp("a", 0)
	if again == "" || fp("a", 0) != again {
		t.Fatal("the fingerprint is empty or changes between exports")
	}
	if fp("a", 0) == fp("a", 1) {
		t.Error("two packages with the same advisory share a fingerprint")
	}
	if first, second := fp("a", 0), fp("b", 0); first != second {
		t.Errorf("the same finding on a retagged image changed fingerprint: %s vs %s", first, second)
	}
}

func TestSARIFDropsAHelpLinkThatIsNotHTTP(t *testing.T) {
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "app:1", "env-a", time.Now(),
		seedVuln{"CVE-OK", "a", "high", ""}, seedVuln{"CVE-JS", "b", "high", ""}, seedVuln{"CVE-REL", "c", "high", ""})
	for id, link := range map[string]string{"CVE-JS": "javascript:alert(1)", "CVE-REL": "/relative/path"} {
		if _, err := database.Exec(`UPDATE scan_vulnerabilities SET url = ? WHERE vuln_id = ?`, link, id); err != nil {
			t.Fatal(err)
		}
	}
	doc, _, err := svc.SARIF(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range doc.Runs[0].Tool.Driver.Rules {
		switch rule.ID {
		case "CVE-OK":
			if rule.HelpURI != "https://example.test/CVE-OK" {
				t.Errorf("a valid https link was dropped: %q", rule.HelpURI)
			}
		default:
			if rule.HelpURI != "" {
				t.Errorf("%s kept a helpUri that is not http(s): %q", rule.ID, rule.HelpURI)
			}
		}
	}
}

func TestSARIFIsCappedAndSaysSo(t *testing.T) {
	old := sarifMaxFindings
	sarifMaxFindings = 2
	t.Cleanup(func() { sarifMaxFindings = old })
	svc, database := newTestService(t)
	seedScan(t, database, "s1", "app:1", "env-a", time.Now(),
		seedVuln{"CVE-L", "a", "low", ""}, seedVuln{"CVE-C", "b", "critical", ""}, seedVuln{"CVE-H", "c", "high", ""}, seedVuln{"CVE-M", "d", "medium", ""})
	doc, _, err := svc.SARIF(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	run := doc.Runs[0]
	if len(run.Results) != 2 || run.Results[0].RuleID != "CVE-C" || run.Results[1].RuleID != "CVE-H" {
		t.Fatalf("the cut must keep the most severe findings: %+v", run.Results)
	}
	if run.Properties["truncated"] != true || run.Properties["totalFindings"] != 4 || run.Properties["omittedFindings"] != 2 {
		t.Errorf("the run does not say it was cut: %v", run.Properties)
	}
	sarifMaxFindings = 10
	whole, _, err := svc.SARIF(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, cut := whole.Runs[0].Properties["truncated"]; cut || len(whole.Runs[0].Results) != 4 {
		t.Errorf("a scan under the cap must not be marked cut: %v", whole.Runs[0].Properties)
	}
}

func TestSARIFOfAMissingScanIsNotFound(t *testing.T) {
	svc, _ := newTestService(t)
	if _, found, err := svc.SARIF(context.Background(), "nope"); err != nil || found {
		t.Fatalf("found=%v err=%v, want not found without an error", found, err)
	}
}

// TestSARIFHelpURIRefusesCredentialsAndInternalHosts: a reference link goes to the report's reader,
// so only an http(s) link to a public DNS name without credentials survives.
func TestSARIFHelpURIRefusesCredentialsAndInternalHosts(t *testing.T) {
	keep := []string{
		"https://avd.aquasec.com/nvd/cve-2024-1",
		"http://example.test/CVE-OK",
		"https://nvd.nist.gov/vuln/detail/CVE-2024-1#top",
	}
	for _, link := range keep {
		if got := sarifHelpURI(link); got != link {
			t.Errorf("%q = %q, want it kept", link, got)
		}
	}
	drop := []string{
		"https://user:pass@example.com/x",
		"https://user@example.com/x",
		"https://localhost/x",
		"https://intranet/x",
		"http://127.0.0.1/x",
		"http://10.0.0.5:8080/x",
		"http://[::1]/x",
		"https://printer.local/x",
		"https://git.corp.internal/x",
		"https://example.com/a\nb",
		"https://example.com/" + strings.Repeat("a", sarifMaxHelpURI),
		"ftp://example.com/x",
		"//example.com/x",
		"",
	}
	for _, link := range drop {
		if got := sarifHelpURI(link); got != "" {
			t.Errorf("%q = %q, want it dropped", link, got)
		}
	}
}
