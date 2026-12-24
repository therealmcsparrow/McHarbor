// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const twoPlatformIndex = `[{"slug":"demo","name":"Demo","versions":[{
	"version":"2026.12.01","build":"202612010000","platform":"linux/amd64","min_mcharbor":"2026.12.03",
	"download_url":"https://c.invalid/files/demo-2026.12.01.tar.gz","checksum":"aa","signature":"sa",
	"sbom_url":"https://c.invalid/files/demo-2026.12.01.tar.gz.spdx.json","sbom_sha256":"ba","sbom_signature":"xa",
	"platforms":{"linux/arm64":{"build":"202612010009",
	"download_url":"https://c.invalid/files/demo-2026.12.01-linux-arm64.tar.gz","checksum":"ar","signature":"sr",
	"sbom_url":"https://c.invalid/files/demo-2026.12.01-linux-arm64.tar.gz.spdx.json","sbom_sha256":"br","sbom_signature":"xr"}}}]}]`

func demoRow(t *testing.T) PluginVersion {
	t.Helper()
	var files []catalogFile
	if err := json.Unmarshal([]byte(twoPlatformIndex), &files); err != nil {
		t.Fatal(err)
	}
	return files[0].Versions[0]
}

// Every download field has to move together: one field left behind pairs an ARM64 tarball with the
// checksum, signature or SBOM of the amd64 one, and the install is refused.
func TestForPlatformTakesTheWholeBuild(t *testing.T) {
	arm := demoRow(t).forPlatform("linux/arm64")
	for field, got := range map[string][2]string{
		"build": {arm.Build, "202612010009"}, "url": {arm.DownloadURL, "https://c.invalid/files/demo-2026.12.01-linux-arm64.tar.gz"},
		"checksum": {arm.Checksum, "ar"}, "signature": {arm.Signature, "sr"},
		"sbom url": {arm.SBOMURL, arm.DownloadURL + ".spdx.json"}, "sbom sha256": {arm.SBOMSHA256, "br"}, "sbom signature": {arm.SBOMSignature, "xr"},
		"version": {arm.Version, "2026.12.01"}, "minimum": {arm.MinMcharbor, "2026.12.03"},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %q, want %q", field, got[0], got[1])
		}
	}
	amd := demoRow(t).forPlatform("linux/amd64")
	if amd.Checksum != "aa" || amd.UnsupportedPlatform || arm.UnsupportedPlatform || arm.Platforms != nil {
		t.Errorf("amd64 row = %+v, arm64 row = %+v", amd, arm)
	}
}

func TestForPlatformSaysWhenThereIsNoBuild(t *testing.T) {
	row := demoRow(t)
	if got := row.forPlatform("linux/riscv64"); !got.UnsupportedPlatform {
		t.Error("a row that names its platforms, none of them this one: want it marked unsupported")
	}
	row.Platforms = nil
	if got := row.forPlatform("linux/arm64"); !got.UnsupportedPlatform {
		t.Error("an amd64-only row on ARM64: want it marked unsupported")
	}
	row.Platform, row.UnsupportedPlatform = "", true
	if got := row.forPlatform("linux/arm64"); got.UnsupportedPlatform {
		t.Error("a row that names no platform: the catalog cannot say, and its own claim is not read")
	}
}

// The index and a local catalog folder both have to give this host its own build.
func TestCatalogReadersPickTheHostBuild(t *testing.T) {
	want := demoRow(t).forPlatform(hostPlatform()).DownloadURL
	remote, err := entriesFromIndex("https://c.invalid/index.json", []byte(twoPlatformIndex))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	one := strings.TrimSuffix(strings.TrimPrefix(twoPlatformIndex, "["), "]")
	if err := os.WriteFile(filepath.Join(dir, "demo.json"), []byte(one), 0o600); err != nil {
		t.Fatal(err)
	}
	local, err := readLocalCatalogDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][]PluginEntry{"remote": remote, "local": local} {
		if len(entries) != 1 || entries[0].DownloadURL != want || entries[0].Versions[0].Platforms != nil {
			t.Errorf("%s catalog = %+v, want the download %s", name, entries, want)
		}
	}
}

func writeELF(t *testing.T, dir, slug string, machine elf.Machine) {
	t.Helper()
	h := elf.Header64{Type: uint16(elf.ET_DYN), Machine: uint16(machine), Version: uint32(elf.EV_CURRENT), Ehsize: 64, Phentsize: 56, Shentsize: 64}
	copy(h.Ident[:], elf.ELFMAG)
	h.Ident[elf.EI_CLASS], h.Ident[elf.EI_DATA], h.Ident[elf.EI_VERSION] = byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)
	var b bytes.Buffer
	if err := binary.Write(&b, binary.LittleEndian, h); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backend", slug+".so"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// An amd64 plugin on ARM64 used to report "installed" and then never load.
func TestCheckProcessorRefusesAnotherProcessor(t *testing.T) {
	dir := t.TempDir()
	if err := checkProcessor(dir, "demo", "arm64"); err != nil {
		t.Fatalf("a plugin without a backend: %v", err)
	}
	writeELF(t, dir, "demo", elf.EM_X86_64)
	if err := checkProcessor(dir, "demo", "amd64"); err != nil {
		t.Fatalf("amd64 plugin on amd64: %v", err)
	}
	err := checkProcessor(dir, "demo", "arm64")
	if !errors.Is(err, ErrWrongProcessor) {
		t.Fatalf("amd64 plugin on arm64 = %v, want ErrWrongProcessor", err)
	}
	if want := "demo is built for amd64 and this server runs on arm64"; !strings.Contains(err.Error(), want) {
		t.Errorf("message = %q, want it to say %q", err, want)
	}
	if streamErrorCode(err, ErrPluginInstallFailed) != ErrPluginWrongProcessor {
		t.Error("the install stream does not report the processor code")
	}
	writeELF(t, dir, "demo", elf.EM_AARCH64)
	if err := checkProcessor(dir, "demo", "arm64"); err != nil {
		t.Fatalf("arm64 plugin on arm64: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backend", "demo.so"), []byte("no ELF"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkProcessor(dir, "demo", "arm64"); err != nil {
		t.Fatalf("a file that is no ELF is the loader's to name: %v", err)
	}
}

// A repair that can only fetch a build for another processor would download and fail on every boot.
func TestRepairSkipsAReleaseWithoutABuildForThisHost(t *testing.T) {
	v := PluginVersion{Version: "2026.12.01", DownloadURL: "https://c.invalid/x"}
	p := InstalledPlugin{Slug: "demo", Version: "2026.12.01"}
	if !repairAvailable([]PluginEntry{{Slug: "demo", Versions: []PluginVersion{v}}}, p, "2026.12.03", false, false) {
		t.Fatal("a release with a build: want a repair")
	}
	v.UnsupportedPlatform = true
	if repairAvailable([]PluginEntry{{Slug: "demo", Versions: []PluginVersion{v}}}, p, "2026.12.03", false, false) {
		t.Fatal("a release without a build for this host: want no repair")
	}
}

// The scripts that write the catalog and the Go that reads it have to agree on every field name.
func TestCatalogScriptsWriteAnARM64BuildTheHostReads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the index script needs a POSIX shell; CI runs it")
	}
	out := t.TempDir()
	files := filepath.Join(out, "files")
	if err := os.MkdirAll(files, 0o755); err != nil {
		t.Fatal(err)
	}
	const base = "https://c.invalid/files/"
	amdName, armName := "demo-2026.12.01.tar.gz", "demo-2026.12.01-linux-arm64.tar.gz"
	_, _, amdSum := boundSBOM(t, files, amdName, "amd64 bytes")
	_, _, armSum := boundSBOM(t, files, armName, "arm64 bytes")
	if err := os.Remove(filepath.Join(files, "raw.json")); err != nil {
		t.Fatal(err)
	}
	sig := strings.Repeat("A", 86) + "=="
	for _, n := range []string{amdName, armName} {
		if err := os.WriteFile(filepath.Join(files, n+".spdx.json.sig"), []byte(sig), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(t.TempDir(), "plugin.yaml")
	if err := os.WriteFile(manifest, []byte("name: Demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if msg, err := runCatalogEntry(t, "write", "--src", filepath.Join(out, "none"), "--out", filepath.Join(out, "demo.json"),
		"--slug", "demo", "--version", "2026.12.01", "--url", base+amdName, "--manifest", manifest, "--min-mcharbor", "2026.12.03",
		"--signature="+sig, "--build", "202612010000", "--sbom-url", base+amdName+".spdx.json", "--sbom-signature="+sig,
		"--arm64-url", base+armName, "--arm64-build", "202612010009", "--arm64-signature="+sig, "--arm64-sbom-signature="+sig); err != nil {
		t.Fatalf("catalog_entry: %v\n%s", err, msg)
	}
	script, err := filepath.Abs(indexScript)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script)
	cmd.Env = append(os.Environ(), "MCHARBOR_PLUGIN_OUTPUT_DIR="+out, "MCHARBOR_PYTHON="+pythonForCatalog(t))
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("index: %v\n%s", err, msg)
	}
	raw, err := os.ReadFile(filepath.Join(out, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed []catalogFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	row := parsed[0].Versions[0]
	amd, arm := row.forPlatform("linux/amd64"), row.forPlatform("linux/arm64")
	if amd.Checksum != amdSum || arm.Checksum != armSum || arm.Build != "202612010009" || arm.DownloadURL != base+armName {
		t.Fatalf("amd64 = %+v\narm64 = %+v", amd, arm)
	}
	if arm.SBOMSHA256 == "" || arm.SBOMSHA256 == amd.SBOMSHA256 || arm.SBOMURL != base+armName+".spdx.json" {
		t.Fatalf("the ARM64 SBOM fields are wrong: %+v", arm)
	}
}
