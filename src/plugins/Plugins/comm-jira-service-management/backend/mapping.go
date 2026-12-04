// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// token is the deterministic correlation token placed in the summary and in a label; it uses
// only [a-z0-9], which Jira's text analyser keeps as one term and which cannot inject into JQL.
func token(dedupKey string) string {
	sum := sha256.Sum256([]byte(dedupKey))
	return "mchk" + hex.EncodeToString(sum[:])[:16]
}

// hashKey returns key unchanged when it fits max, and a stable sha256 digest otherwise.
func hashKey(key string, max int) string {
	if len(key) <= max {
		return key
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// jqlQuote double-quotes a JQL value, escaping the quote and the backslash.
func jqlQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func searchPath(cfg jsmConfig) string {
	if cfg.Deployment == "cloud" {
		return "/rest/api/2/search/jql"
	}
	return "/rest/api/2/search"
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func truncate(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// describe renders an event as plain text, which Jira v2 accepts on both Cloud and Data Center.
func describe(ev incident.Event) string {
	var b strings.Builder
	b.WriteString(ev.Message)
	for _, kv := range [][2]string{{"Environment", ev.EnvironmentName}, {"Subject", ev.SubjectName}, {"Alert", ev.AlertName}, {"McHarbor key", ev.DedupKey}, {"Link", ev.Link}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "\n%s: %s", kv[0], kv[1])
		}
	}
	return strings.TrimSpace(b.String())
}

// recoveryNote is deliberately neutral: the transition comment is public by default on JSM, so
// it never includes alert internals.
const recoveryNote = "Recovered in McHarbor."
