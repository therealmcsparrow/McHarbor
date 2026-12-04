// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sbomBindScript = "../../../../../scripts/development/sbom_bind.py"
const indexScript = "../../../../../scripts/development/build-plugin-catalog-index.sh"

func runSBOMBind(t *testing.T, args ...string) (string, error) {
	t.Helper()
	script, err := filepath.Abs(sbomBindScript)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(pythonForCatalog(t), append([]string{"-I", script}, args...)...).CombinedOutput()
	return string(out), err
}

func hexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// rawSyftSBOM is the shape syft emits before binding: a document with packages and no root package.
const rawSyftSBOM = `{"spdxVersion":"SPDX-2.3","dataLicense":"CC0-1.0","SPDXID":"SPDXRef-DOCUMENT","name":"scan",` +
	`"documentNamespace":"https://example.invalid/x","creationInfo":{"created":"2026-12-04T00:00:00Z","creators":["Tool: syft"]},` +
	`"packages":[{"SPDXID":"SPDXRef-Package-go-module-x","name":"example.com/x","versionInfo":"v1.0.0","downloadLocation":"NOASSERTION"}],` +
	`"relationships":[]}`

// boundSBOM runs sbom_bind.py bind over a throwaway tarball and returns the tarball path, its bytes' sha256 and the SBOM path.
func boundSBOM(t *testing.T, dir, tarName, content string) (tar, sbom, sum string) {
	t.Helper()
	tar = filepath.Join(dir, tarName)
	if err := os.WriteFile(tar, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := filepath.Join(dir, "raw.json")
	if err := os.WriteFile(raw, []byte(rawSyftSBOM), 0o600); err != nil {
		t.Fatal(err)
	}
	sbom = tar + ".spdx.json"
	out, err := runSBOMBind(t, "bind", "--in", raw, "--out", sbom, "--slug", "demo", "--version", "2026.12.01", "--tarball", tar)
	if err != nil {
		t.Fatalf("bind: %v\n%s", err, out)
	}
	return tar, sbom, hexSum([]byte(content))
}

// TestSBOMBindPutsTheTarballHashInsideTheDocument: the signed SBOM must name the tarball
// it describes, so a pairing can be checked without trusting the index.
func TestSBOMBindPutsTheTarballHashInsideTheDocument(t *testing.T) {
	dir := t.TempDir()
	_, sbom, sum := boundSBOM(t, dir, "demo-2026.12.01.tar.gz", "tarball-bytes")
	raw, err := os.ReadFile(sbom)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Packages []struct {
			SPDXID          string `json:"SPDXID"`
			PackageFileName string `json:"packageFileName"`
			Checksums       []struct{ Algorithm, ChecksumValue string }
		} `json:"packages"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, p := range doc.Packages {
		if p.SPDXID == "SPDXRef-Package-demo" {
			if p.PackageFileName != "demo-2026.12.01.tar.gz" || len(p.Checksums) != 1 ||
				p.Checksums[0].Algorithm != "SHA256" || p.Checksums[0].ChecksumValue != sum {
				t.Fatalf("root package = %+v, want the tarball name and sha256 %s", p, sum)
			}
			return
		}
	}
	t.Fatalf("no SPDXRef-Package-demo in %s", raw)
}

// TestSBOMVerifyRefusesTheWrongTarball: an SBOM bound to one tarball must not verify against another.
func TestSBOMVerifyRefusesTheWrongTarball(t *testing.T) {
	dir := t.TempDir()
	tar, sbom, _ := boundSBOM(t, dir, "demo-2026.12.01.tar.gz", "tarball-bytes")
	if out, err := runSBOMBind(t, "verify", "--sbom", sbom, "--slug", "demo", "--tarball", tar); err != nil {
		t.Fatalf("the matching tarball was refused: %v\n%s", err, out)
	}
	// Same file name, different bytes: only the hash can tell these apart.
	otherDir := t.TempDir()
	other := filepath.Join(otherDir, "demo-2026.12.01.tar.gz")
	if err := os.WriteFile(other, []byte("different-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runSBOMBind(t, "verify", "--sbom", sbom, "--slug", "demo", "--tarball", other); err == nil {
		t.Fatalf("an SBOM bound to another tarball was accepted: %s", out)
	}
}

func sbomEntryArgs(dir, sbomURL, sbomSig string) []string {
	manifest := filepath.Join(dir, "plugin.yaml")
	args := []string{"write",
		"--src", filepath.Join(dir, "src.json"), "--out", filepath.Join(dir, "demo.json"),
		"--slug", "demo", "--version", "2026.12.01",
		"--url", "https://example.invalid/files/demo-2026.12.01.tar.gz",
		"--manifest", manifest, "--min-mcharbor", "2026.12.01",
		"--signature=" + testSignature, "--build", "202612040000"}
	if sbomURL != "" {
		args = append(args, "--sbom-url", sbomURL)
	}
	if sbomSig != "" {
		args = append(args, "--sbom-signature="+sbomSig)
	}
	return args
}

// TestCatalogEntryRefusesAnSBOMWithoutASignature: an sbom_url that nothing signed would
// let the Store claim a document verified that no key ever covered.
func TestCatalogEntryRefusesAnSBOMWithoutASignature(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte("name: \"Demo\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := "https://example.invalid/files/demo-2026.12.01.tar.gz.spdx.json"
	cases := map[string][]string{
		"no signature":                    sbomEntryArgs(dir, good, ""),
		"short signature":                 sbomEntryArgs(dir, good, "c2hvcnQ="),
		"not the sibling of the download": sbomEntryArgs(dir, "https://example.invalid/files/other.spdx.json", testSignature),
		"plain http":                      sbomEntryArgs(dir, strings.Replace(good, "https", "http", 1), testSignature),
	}
	for name, args := range cases {
		if out, err := runCatalogEntry(t, args...); err == nil {
			t.Errorf("%s: accepted: %s", name, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "demo.json")); err == nil {
		t.Fatal("a refused SBOM still wrote the entry")
	}
	if out, err := runCatalogEntry(t, sbomEntryArgs(dir, good, testSignature)...); err != nil {
		t.Fatalf("a well-formed SBOM row was refused: %v\n%s", err, out)
	}
	got := readWritten(t, filepath.Join(dir, "demo.json"))
	if len(got.Versions) != 1 || got.Versions[0].SBOMURL != good || got.Versions[0].SBOMSignature != testSignature {
		t.Fatalf("row = %+v, want the sbom fields written", got.Versions)
	}
}

// indexWithSBOM lays a catalog folder with one plugin whose SBOM was bound to boundTo, runs the
// index builder and returns the builder's output and the parsed index row.
func indexWithSBOM(t *testing.T, sbomName string, mutate func(dir string)) (string, PluginVersion, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("bash is needed to run the index builder: %v", err)
	}
	dir := t.TempDir()
	files := filepath.Join(dir, "files")
	if err := os.MkdirAll(files, 0o755); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	tar, sbom, _ := boundSBOM(t, work, "demo-2026.12.01.tar.gz", "tarball-bytes")
	copyFile(t, tar, filepath.Join(files, "demo-2026.12.01.tar.gz"))
	copyFile(t, sbom, filepath.Join(files, sbomName))
	if err := os.WriteFile(filepath.Join(files, "demo-2026.12.01.tar.gz.spdx.json.sig"), []byte(testSignature), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.yaml"), []byte("name: \"Demo\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runCatalogEntry(t, sbomEntryArgs(dir, "https://example.invalid/files/demo-2026.12.01.tar.gz.spdx.json", testSignature)...); err != nil {
		t.Fatalf("entry: %v\n%s", err, out)
	}
	if err := os.Remove(filepath.Join(dir, "plugin.yaml")); err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(dir)
	}
	script, err := filepath.Abs(indexScript)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, script)
	cmd.Env = append(os.Environ(), "MCHARBOR_PLUGIN_OUTPUT_DIR="+dir, "MCHARBOR_PYTHON="+pythonForCatalog(t))
	out, runErr := cmd.CombinedOutput()
	var row PluginVersion
	if runErr == nil {
		raw, err := os.ReadFile(filepath.Join(dir, "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		var index []struct{ Versions []PluginVersion }
		if err := json.Unmarshal(raw, &index); err != nil || len(index) != 1 || len(index[0].Versions) != 1 {
			t.Fatalf("index = %s (%v)", raw, err)
		}
		row = index[0].Versions[0]
	}
	return string(out), row, runErr
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestIndexBuilderWritesSBOMHashAndTarballChecksum: the index row carries sbom_sha256 beside
// checksum, both computed from the files, never taken from the entry.
func TestIndexBuilderWritesSBOMHashAndTarballChecksum(t *testing.T) {
	var sbomBytes []byte
	out, row, err := indexWithSBOM(t, "demo-2026.12.01.tar.gz.spdx.json", func(dir string) {
		b, rerr := os.ReadFile(filepath.Join(dir, "files", "demo-2026.12.01.tar.gz.spdx.json"))
		if rerr != nil {
			t.Fatal(rerr)
		}
		sbomBytes = b
	})
	if err != nil {
		t.Fatalf("index builder: %v\n%s", err, out)
	}
	if row.SBOMSHA256 != hexSum(sbomBytes) || row.Checksum != hexSum([]byte("tarball-bytes")) {
		t.Fatalf("row = %+v, want sbom_sha256 %s", row, hexSum(sbomBytes))
	}
}

// TestIndexBuilderRefusesAnSBOMBoundToAnotherTarball: the builder reads the SBOM's own
// tarball hash and stops when it is not the tarball it is about to list.
func TestIndexBuilderRefusesAnSBOMBoundToAnotherTarball(t *testing.T) {
	out, _, err := indexWithSBOM(t, "demo-2026.12.01.tar.gz.spdx.json", func(dir string) {
		p := filepath.Join(dir, "files", "demo-2026.12.01.tar.gz")
		if werr := os.WriteFile(p, []byte("swapped-tarball"), 0o600); werr != nil {
			t.Fatal(werr)
		}
	})
	if err == nil {
		t.Fatalf("an SBOM bound to another tarball was indexed:\n%s", out)
	}
}

// TestIndexBuilderRefusesAnSBOMRowWithNoSBOMFile: sbom_sha256 cannot be written for a file
// that is not there, and a row without it must not claim an SBOM.
func TestIndexBuilderRefusesAnSBOMRowWithNoSBOMFile(t *testing.T) {
	out, _, err := indexWithSBOM(t, "stray.spdx.json", nil)
	if err == nil {
		t.Fatalf("a row naming an absent SBOM was indexed:\n%s", out)
	}
}

// TestIndexBuilderRefusesASignatureThatIsNotTheSidecar: the row's sbom_signature must be
// the one on disk next to the SBOM.
func TestIndexBuilderRefusesASignatureThatIsNotTheSidecar(t *testing.T) {
	out, _, err := indexWithSBOM(t, "demo-2026.12.01.tar.gz.spdx.json", func(dir string) {
		p := filepath.Join(dir, "files", "demo-2026.12.01.tar.gz.spdx.json.sig")
		if werr := os.WriteFile(p, []byte("/"+strings.Repeat("B", 85)+"=="), 0o600); werr != nil {
			t.Fatal(werr)
		}
	})
	if err == nil {
		t.Fatalf("a row whose sbom_signature differs from the sidecar was indexed:\n%s", out)
	}
}
