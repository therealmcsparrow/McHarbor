// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package modules

import (
	"io/fs"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// The three registries a module's init() uses today are the sinks module.Contribute takes in
// Phase 6; this fails to compile when one of them drifts from module.Sink.
var (
	_ module.Sink[rbac.PermissionEntry] = rbac.ModulePermissions
	_ module.Sink[i18n.Messages]        = i18n.ModuleMessages
	_ module.Sink[fs.FS]                = db.ModuleMigrations
)
