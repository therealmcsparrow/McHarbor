// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
)

// appDataBase is where the catalog's templates keep app data when no data root is set.
const appDataBase = "/opt/appdata"

// appDataKind classifies a volume source against the /opt/appdata convention.
type appDataKind int

const (
	appDataNone   appDataKind = iota // not under /opt/appdata, or a path that climbs out of it
	appDataOwn                       // /opt/appdata/<this app's slug>[/...]
	appDataShared                    // /opt/appdata/<another app>[/...], a share between apps
)

// rewriteAppDataSource moves an own-slug /opt/appdata source under dir/<service>, keeping the
// sub-path. A path that climbs out of /opt/appdata once cleaned, such as .../slug/../../etc, is
// never rewritten, so a default cannot be steered outside the root.
func rewriteAppDataSource(src, slug, serviceName, dir string) (string, appDataKind) {
	if !strings.HasPrefix(src, appDataBase+"/") {
		return src, appDataNone
	}
	rest, ok := strings.CutPrefix(path.Clean(src), appDataBase+"/")
	if !ok {
		return src, appDataNone
	}
	owner, sub, _ := strings.Cut(rest, "/")
	if owner != slug {
		return src, appDataShared
	}
	return path.Join(dir, serviceName, sub), appDataOwn
}

// rootVolumes returns volumes with every "Use default" row rewritten under dir, plus the
// sources of "Use default" rows that name another app's folder and so stay put.
func rootVolumes(volumes []VolumeMount, slug, serviceName, dir string) ([]VolumeMount, []string) {
	out := make([]VolumeMount, len(volumes))
	var shared []string
	for i, v := range volumes {
		if v.UseDefault {
			rewritten, kind := rewriteAppDataSource(v.Host, slug, serviceName, dir)
			if kind == appDataShared {
				shared = append(shared, v.Host)
			}
			v.Host = rewritten
		}
		out[i] = v
	}
	return out, shared
}

// usesDefaultData reports whether {{appDataPath}} should follow the root: when the install has
// no volume rows (the template's own apply) or at least one row kept "Use default".
func usesDefaultData(volumes []VolumeMount) bool {
	if len(volumes) == 0 {
		return true
	}
	for _, v := range volumes {
		if v.UseDefault {
			return true
		}
	}
	return false
}

// rootDefaultEnv moves environment values that are still the template's own /opt/appdata
// default (some catalog entries name their data folders through variables, not volume rows)
// under dir; a value the operator changed is theirs and stays.
func rootDefaultEnv(envVars map[string]string, app AppTemplate, serviceName, dir string) map[string]string {
	var out map[string]string
	for _, ev := range app.EnvVars {
		cur, ok := envVars[ev.Key]
		if !ok || ev.Default == "" || cur != ev.Default {
			continue
		}
		moved, kind := rewriteAppDataSource(cur, app.Slug, serviceName, dir)
		if kind != appDataOwn {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(envVars))
			for k, v := range envVars {
				out[k] = v
			}
		}
		out[ev.Key] = moved
	}
	if out == nil {
		return envVars
	}
	return out
}

// rootLiteralAppData rewrites a hand-written /opt/appdata/<slug> in an override template (one
// bundled app does) to target; only a whole path segment matches, so another app's folder that
// merely starts with the slug is left alone.
func rootLiteralAppData(override, slug, target string) string {
	if override == "" || !strings.Contains(override, appDataBase+"/"+slug) {
		return override
	}
	re := regexp.MustCompile(regexp.QuoteMeta(appDataBase+"/"+slug) + `($|[/:"'\s])`)
	return re.ReplaceAllString(override, strings.ReplaceAll(target, "$", "$$")+"$1")
}

// dataRootName is the folder name a stack takes under the root; it mirrors the stacks
// module's name sanitiser, which this module may not import, so both claim the same folder.
func dataRootName(stackName string) string {
	var b strings.Builder
	for _, c := range stackName {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			b.WriteRune(c)
		} else {
			b.WriteRune('-')
		}
	}
	name := strings.ToLower(strings.Trim(b.String(), "-"))
	if name == "" {
		return "stack"
	}
	return name
}

// installPlan is everything an install computes before the stack exists.
type installPlan struct {
	Compose string
	EnvVars map[string]string
	// DataDir is the <root>/<stack> folder claimed for this install; empty when no root is set.
	DataDir string
	// Shared lists "Use default" sources left in another app's /opt/appdata folder.
	Shared []string
}

// SetDataRoot wires the optional data-root resolver; nil leaves every install on /opt/appdata.
func (s *Service) SetDataRoot(r dr.Resolver) { s.dataRoot = r }

// planInstall merges the request into the template and renders its compose. With a data root
// set it first claims <root>/<stack>, and rows that kept "Use default" (every row when the
// request names none) follow it; with none the result is exactly the legacy install.
func (s *Service) planInstall(ctx context.Context, app AppTemplate, req InstallRequest) (installPlan, error) {
	stackName := req.Name
	if stackName == "" {
		stackName = app.Slug
	}
	ports, volumes, envVars := mergeOverrides(app, req)
	name := dataRootName(stackName)
	dir, rooted, err := dr.AllocateIn(ctx, s.dataRoot, req.EnvironmentID, dr.Allocation{Name: name, Kind: "stack", Ref: name})
	if err != nil {
		return installPlan{}, fmt.Errorf("allocating the data directory: %w", err)
	}
	if rooted && len(req.Volumes) == 0 {
		volumes = append([]VolumeMount(nil), volumes...)
		for i := range volumes {
			volumes[i].UseDefault = true
		}
	}
	compose, shared := generateComposeRooted(app, stackName, ports, volumes, envVars, req.Network, dir)
	return installPlan{Compose: compose, EnvVars: envVars, DataDir: dir, Shared: shared}, nil
}

// releaseTimeout bounds a release that runs after the install's own context may have ended.
const releaseTimeout = 10 * time.Second

// releaseDataDir frees the <root>/<stack> name an install claimed, after the install failed or
// the app was uninstalled. A failure is logged, because the caller's outcome is already decided.
func (s *Service) releaseDataDir(ctx context.Context, envID, stackName string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := dr.ReleaseIn(ctx, s.dataRoot, envID, "stack", dataRootName(stackName)); err != nil {
		s.logger.Warn("appstore: releasing the data-root folder name failed", "env", envID, "stack", stackName, "error", err)
	}
}

// releasePlannedDir releases what planInstall claimed; a plan with no DataDir claimed nothing.
func (s *Service) releasePlannedDir(ctx context.Context, envID, stackName string, plan installPlan) {
	if plan.DataDir != "" {
		s.releaseDataDir(ctx, envID, stackName)
	}
}

// installPlanMessage words a planInstall failure for the progress stream.
func installPlanMessage(err error) string {
	if errors.Is(err, dr.ErrNameTaken) {
		return "another workload already uses this name under the data root"
	}
	return "installation failed"
}
