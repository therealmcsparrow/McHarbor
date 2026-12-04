// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestMountHandsTheRuntimesToBothServices checks the runtimes main.go passes as a Mount
// argument (they used to be eight setter calls after Mount) reach the trigger service and
// the handler's service, and that an empty Runtimes leaves every adapter unset.
func TestMountHandsTheRuntimesToBothServices(t *testing.T) {
	app := &router.AppDeps{Config: &config.Config{DataDir: t.TempDir()}, Logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), Spec: apispec.NewRegistry()}
	plugins := NewPluginNodeRuntime(func() any { return nil })
	ts := NewTriggerService(app, NewHub(), nil)
	MountWithTriggerService(app, ts, Runtimes{PluginNodes: plugins})
	if ts.service.pluginNodes == nil || ts.handler.service.pluginNodes == nil {
		t.Fatal("PluginNodes did not reach both services")
	}
	if ts.service.imageScanner != nil || ts.service.backupRunner != nil || ts.service.customExecutor != nil {
		t.Fatal("a nil runtime was installed")
	}

	bare := NewTriggerService(app, NewHub(), nil)
	MountWithTriggerService(app, bare, Runtimes{})
	if bare.service.pluginNodes != nil {
		t.Fatal("an empty Runtimes installed a plugin node runtime")
	}
}
