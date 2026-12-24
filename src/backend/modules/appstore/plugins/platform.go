// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"debug/elf"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrWrongProcessor refuses a plugin whose .so was compiled for another processor: it installs
// without complaint and then never loads.
var ErrWrongProcessor = errors.New("plugin is built for another processor")

// PlatformBuild is one release's artifact for a platform other than the row's own. It carries its
// own stamp because each platform is built, signed and described separately.
type PlatformBuild struct {
	Build         string `json:"build,omitempty"`
	DownloadURL   string `json:"download_url"`
	Checksum      string `json:"checksum,omitempty"`
	Signature     string `json:"signature,omitempty"`
	SBOMURL       string `json:"sbom_url,omitempty"`
	SBOMSHA256    string `json:"sbom_sha256,omitempty"`
	SBOMSignature string `json:"sbom_signature,omitempty"`
}

// hostPlatform names this host the way a catalog does. Plugins only load on Linux, so a
// development host on another system still reads the catalog as the Linux host it stands in for.
func hostPlatform() string { return "linux/" + runtime.GOARCH }

// forPlatform returns the row with the artifact built for platform in its download fields. The row's
// own fields stay the linux/amd64 build, which is all a host from before 2026.12.04 reads. A row that
// names no platform is taken as it is, and the installer checks the .so itself.
func (v PluginVersion) forPlatform(platform string) PluginVersion {
	builds := v.Platforms
	v.Platforms, v.UnsupportedPlatform = nil, false
	if v.Platform == platform {
		return v
	}
	if b, ok := builds[platform]; ok && strings.TrimSpace(b.DownloadURL) != "" {
		v.Platform, v.Build, v.DownloadURL = platform, b.Build, b.DownloadURL
		v.Checksum, v.Signature = b.Checksum, b.Signature
		v.SBOMURL, v.SBOMSHA256, v.SBOMSignature = b.SBOMURL, b.SBOMSHA256, b.SBOMSignature
		return v
	}
	v.UnsupportedPlatform = v.Platform != ""
	return v
}

// elfProcessors maps the processors McHarbor ships for to their ELF machine.
var elfProcessors = map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}

// checkProcessor refuses an extracted plugin whose .so is for another processor than arch. A plugin
// without a backend passes, and a file that is no ELF at all is left to the loader, which names it.
func checkProcessor(dir, slug, arch string) error {
	want, known := elfProcessors[arch]
	if !known {
		return nil
	}
	f, err := elf.Open(filepath.Join(dir, "backend", slug+".so"))
	if err != nil {
		var format *elf.FormatError
		if errors.Is(err, fs.ErrNotExist) || errors.As(err, &format) {
			return nil
		}
		return fmt.Errorf("reading the plugin binary: %w", err)
	}
	got := f.Machine
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing the plugin binary: %w", err)
	}
	if got == want {
		return nil
	}
	name := got.String()
	for a, m := range elfProcessors {
		if m == got {
			name = a
		}
	}
	return fmt.Errorf("%w: %s is built for %s and this server runs on %s", ErrWrongProcessor, slug, name, arch)
}
