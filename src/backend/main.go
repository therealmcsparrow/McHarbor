// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// composition root: builds the platform, boots every linked module through the module
// host and serves; the modules themselves are linked by internal/modules and ordered by
// the resolver, so nothing here lists them.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	_ "time/tzdata"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helpermode"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
	// Blank import: keeps the third-party SDKs plugins compile against pinned
	// as direct dependencies of the host module (see core/sdkcompat).
	_ "github.com/therealmcsparrow/mcharbor/core/sdkcompat"
	appversion "github.com/therealmcsparrow/mcharbor/core/version"
	// Blank import: links every module, each of which registers itself from init().
	_ "github.com/therealmcsparrow/mcharbor/internal/modules"
	"github.com/therealmcsparrow/mcharbor/modules/settings"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
)

func main() {
	if len(os.Args) > 1 {
		if code, ok := runSubcommand(os.Args[1], os.Args[2:]); ok {
			os.Exit(code)
		}
	}
	os.Exit(run())
}

// runSubcommand runs one of the helper modes the same binary is started in, and reports
// whether name was one.
func runSubcommand(name string, args []string) (int, bool) {
	var run func(context.Context) error
	var what string
	switch name {
	case "self-update-helper":
		run, what = stacks.RunSelfUpdateHelper, "self-update helper"
	case "self-start-watchdog":
		run, what = stacks.RunSelfStartWatchdog, "self-start watchdog"
	case "backup-secret-helper":
		run, what = settings.RunBackupSecretHelper, "backup secret helper"
	case "restore-local":
		return runRestoreLocal(args, os.Stdin, os.Stdout, os.Stderr), true
	default:
		// A module's child-process entry (helpermode.Prefix names), registered from its init().
		if fn, ok := helpermode.Lookup(name); ok {
			return fn(args, os.Stdin, os.Stdout, os.Stderr), true
		}
		return 0, false
	}
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "%s failed: %v\n", what, err)
		return 1, true
	}
	return 0, true
}

// run builds the platform, boots the modules, builds the router and serves until a
// signal or a self-restart; it returns the exit code.
func run() int {
	p, err := newPlatform()
	defer p.close()
	if err != nil {
		return 1
	}

	host := module.NewHost(module.WithBus(p.bus), module.WithLogger(p.logger))
	mods, err := module.Registered()
	if err == nil {
		err = host.Add(mods...)
	}
	if err == nil {
		err = p.supply(host)
	}
	if err == nil {
		err = host.Boot(context.Background())
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), docker.CallTimeout)
		defer cancel()
		if err := host.Stop(ctx); err != nil {
			p.logger.Error("module shutdown", "error", err)
		}
	}()
	if err != nil {
		p.logger.Error("module boot failed", "error", err)
		return 1
	}

	r := router.New(p.app)
	if code, done := p.emit(r); done {
		return code
	}
	return p.serve(r)
}

// emit writes the route table or the OpenAPI document when asked to and reports that
// the process should exit instead of serving.
func (p *platform) emit(r chi.Router) (int, bool) {
	if path := os.Getenv(routeDumpEnv); path != "" {
		if err := writeRouteTable(path, r); err != nil {
			p.logger.Error("failed to write the route table", "path", path, "error", err)
			return 1, true
		}
		return 0, true
	}
	path := os.Getenv(apispec.EmitEnv)
	if path == "" {
		return 0, false
	}
	if err := apispec.WriteDocument(path, p.app.Spec, appversion.Current()); err != nil {
		p.logger.Error("failed to write OpenAPI document", "path", path, "error", err)
		return 1, true
	}
	unrecorded, err := apispec.Unrecorded(p.app.Spec, r)
	if err != nil {
		p.logger.Error("failed to walk the router for unrecorded routes", "error", err)
		return 1, true
	}
	driftPath := filepath.Join(filepath.Dir(path), "unrecorded-routes.txt")
	if err := os.WriteFile(driftPath, []byte(strings.Join(unrecorded, "\n")+"\n"), 0o644); err != nil {
		p.logger.Error("failed to write the unrecorded route list", "path", driftPath, "error", err)
		return 1, true
	}
	p.logger.Info("wrote OpenAPI document", "path", path, "operations", p.app.Spec.Len(), "unrecorded", len(unrecorded))
	return 0, true
}

// describeModules is what GET /api/system/modules reports: the host's modules in boot
// order, and the values the platform supplied.
func (p *platform) describeModules(h *module.Host) func() ([]module.Info, []string, error) {
	return func() ([]module.Info, []string, error) {
		infos, err := h.Describe()
		return infos, h.Supplied(), err
	}
}
