// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package api_test

// The route contracts compare openapi.json against rbac.CatalogSeed(); module-owned keys
// join that catalog only when their module is linked, so this test binary links them all.
import _ "github.com/therealmcsparrow/mcharbor/internal/modules"
