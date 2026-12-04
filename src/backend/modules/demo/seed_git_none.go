// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build no_gitops

package demo

import (
	"context"
	"database/sql"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/demo/estate"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// A build without GitOps has no pipelines to show, so demo mode seeds no Git story, adds
// no preview hosts and stands up no pipeline-owned stacks.

func addPreviewHosts(context.Context, *sql.DB, *estate.Estate, time.Time) ([]string, error) {
	return nil, nil
}

func seedGitOps(context.Context, *sql.DB, *encryption.Service, string, *estate.Estate,
	map[string]string, []string, time.Time) (gitSeedCounts, error) {
	return gitSeedCounts{}, nil
}

func standUpGitOpsStacks(context.Context, *sql.DB, *estate.Estate, map[string]string) (int, error) {
	return 0, nil
}
