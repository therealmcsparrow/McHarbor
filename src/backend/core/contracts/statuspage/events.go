// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspage

import "github.com/therealmcsparrow/mcharbor/core/hooks"

// CacheInvalidated says a page, its items, its publication or its custom hostname changed,
// so every node's hostname table and rendered pages are stale.
type CacheInvalidated struct{}

// CacheInvalidatedEvent is published by the node that made the change; main shares it over
// the cluster bridge, so the other nodes forget at once instead of after their TTLs.
var CacheInvalidatedEvent = hooks.NewEvent[CacheInvalidated]("statuspage.cache_invalidated")
