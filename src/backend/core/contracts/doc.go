// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package contracts is the family of typed contracts one module provides and
// another consumes, so neither imports the other and no string-keyed lookup sits between them.
//
// Each subpackage holds one consumer-shaped interface and its module.Key; main.go
// passes the provider in. Never import this family from core/plugin/** or a plugin-linked package.
//
// Layer: platform.
package contracts
