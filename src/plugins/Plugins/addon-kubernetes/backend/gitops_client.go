// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"fmt"
	"sync"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

// dynamicClients builds the dynamic client the GitOps view reads CRDs through, from the
// same connection and trust as the pool's typed clientset: the cluster has answered the
// pool's /version probe first, and the same dial guard and body stripper apply.
//
// A client is cached against the clientset it was derived from. A cluster edit makes the
// pool drop and rebuild its clientset, and the changed pointer rebuilds this one too.
type dynamicClients struct {
	pool *ClientPool

	mu    sync.Mutex
	cache map[string]dynamicEntry
}

type dynamicEntry struct {
	from *kubernetes.Clientset
	dyn  dynamic.Interface
}

func newDynamicClients(pool *ClientPool) *dynamicClients {
	return &dynamicClients{pool: pool, cache: map[string]dynamicEntry{}}
}

// client resolves the cluster id (empty means the default) and returns its GitOps client.
func (d *dynamicClients) client(ctx context.Context, clusterID string) (gitopsClient, string, error) {
	resolved, err := d.pool.ResolveClusterID(ctx, clusterID)
	if err != nil {
		return gitopsClient{}, "", err
	}
	cs, err := d.pool.Get(ctx, resolved)
	if err != nil {
		return gitopsClient{}, resolved, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if entry, ok := d.cache[resolved]; ok && entry.from == cs {
		return gitopsClient{dyn: entry.dyn, disc: cs.Discovery()}, resolved, nil
	}
	d.pool.mu.RLock()
	trust := d.pool.trust[resolved]
	d.pool.mu.RUnlock()
	conn, err := d.pool.store.connection(ctx, resolved)
	if err != nil {
		return gitopsClient{}, resolved, err
	}
	cfg, err := conn.restConfigFor(trust)
	if err != nil {
		return gitopsClient{}, resolved, err
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return gitopsClient{}, resolved, fmt.Errorf("creating dynamic client for cluster %s: %w", resolved, err)
	}
	d.cache[resolved] = dynamicEntry{from: cs, dyn: dyn}
	return gitopsClient{dyn: dyn, disc: cs.Discovery()}, resolved, nil
}
