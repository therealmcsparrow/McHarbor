// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package modules links every module: each registers itself with the module host, and its
// permissions, message codes and migrations, from init() (decision D3). main imports it
// blank to boot them; cmd/permdump and the api contract tests import it for the catalog.
// all_gen.go and the edition files all_<module>_gen.go are generated.
package modules

//go:generate go run ./gen
