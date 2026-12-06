// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import "errors"

// ErrNameTaken is what Resolver.Allocate's error matches when another live workload owns the
// folder, so a consumer answers 409 without importing the module that holds the clash detail.
var ErrNameTaken = errors.New("data root name already taken")
