// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package dialectaudit finds SQLite-only SQL that would survive translation onto an external
// driver; core and module migrations share it so both corpora are held to one standard.
package dialectaudit

import (
	"regexp"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// Constructs are the functions and syntax that exist only in SQLite, so a statement still
// carrying one after db.TranslateStatement fails at apply time on MySQL or MSSQL.
var Constructs = map[string]*regexp.Regexp{
	"json_each":        regexp.MustCompile(`(?i)\bjson_each\s*\(`),
	"json_group_array": regexp.MustCompile(`(?i)\bjson_group_array\s*\(`),
	"json_insert":      regexp.MustCompile(`(?i)\bjson_insert\s*\(`),
	// Case-sensitive on purpose: MySQL's own spelling is JSON_OBJECT, which the translation
	// emits, so only the lowercase SQLite form is a survivor.
	"json_object":    regexp.MustCompile(`\bjson_object\s*\(`),
	"json_extract":   regexp.MustCompile(`(?i)\bjson_extract\s*\(`),
	"randomblob":     regexp.MustCompile(`(?i)\brandomblob\s*\(`),
	"strftime":       regexp.MustCompile(`(?i)\bstrftime\s*\(`),
	"datetime(":      regexp.MustCompile(`(?i)\bdatetime\s*\(\s*'`),
	"INSERT OR":      regexp.MustCompile(`(?i)\bINSERT\s+OR\s+(IGNORE|REPLACE)\b`),
	"COLLATE NOCASE": regexp.MustCompile(`(?i)\bCOLLATE\s+NOCASE\b`),
	"AUTOINCREMENT":  regexp.MustCompile(`(?i)\bAUTOINCREMENT\b`),
	"PRAGMA":         regexp.MustCompile(`(?i)^\s*PRAGMA\b`),
}

// Finding is one construct that survived translation, with the statement's opening line.
type Finding struct {
	Construct string
	Statement string
}

// Survivors translates every executable statement of body for driver and returns each
// SQLite-only construct still present; statements the driver skips are not audited.
func Survivors(driver db.Driver, body string) []Finding {
	var out []Finding
	for _, stmt := range db.SplitStatements(body) {
		action := db.ClassifyStatement(driver, stmt)
		if action == db.SkipStatement || action == db.SkipStatementLoudly {
			continue
		}
		translated := stripComments(db.TranslateStatement(driver, stmt))
		for name, re := range Constructs {
			if re.MatchString(translated) {
				out = append(out, Finding{Construct: name, Statement: firstLine(stmt)})
			}
		}
	}
	return out
}

// ExternalDrivers are the drivers the audit covers.
var ExternalDrivers = []db.Driver{db.DriverPostgres, db.DriverMySQL, db.DriverMSSQL}

func stripComments(stmt string) string {
	var out strings.Builder
	for _, line := range strings.Split(stmt, "\n") {
		if idx := strings.Index(line, "--"); idx >= 0 {
			line = line[:idx]
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	return out.String()
}

func firstLine(stmt string) string {
	for _, line := range strings.Split(stmt, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if len(trimmed) > 90 {
			return trimmed[:90] + "…"
		}
		return trimmed
	}
	return ""
}
