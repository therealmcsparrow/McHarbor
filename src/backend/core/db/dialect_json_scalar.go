// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"regexp"
	"strings"
)

// json_valid and json_set are SQLite scalars that module and plugin migrations use
// to guard and patch JSON held in text columns. MySQL has both under the same names;
// Postgres and SQL Server need them rewritten.
var (
	jsonValidRE = regexp.MustCompile(`(?i)\bjson_valid\s*\(`)
	jsonSetRE   = regexp.MustCompile(`(?i)\bjson_set\s*\(`)
	// jsonDottedPathRE is a `'$.a.b'` path, the only shape the rewrite translates.
	jsonDottedPathRE = regexp.MustCompile(`^'\$\.([a-z0-9_]+(?:\.[a-z0-9_]+)*)'$`)
)

// postgresJSONPath turns `'$.a.b'` into the text-array path `'{a,b}'` Postgres takes.
func postgresJSONPath(path string) (string, bool) {
	m := jsonDottedPathRE.FindStringSubmatch(strings.TrimSpace(path))
	if m == nil {
		return "", false
	}
	return "'{" + strings.ReplaceAll(m[1], ".", ",") + "}'", true
}

// translateJSONScalarsPostgres rewrites json_valid into `IS JSON` (Postgres 16+) and
// a single-pair json_set on a dotted path into jsonb_set.
func translateJSONScalarsPostgres(stmt string) string {
	out := rewriteCall(stmt, jsonValidRE, func(arg string) string {
		return "((" + arg + ") IS JSON)"
	})
	return rewriteCall(out, jsonSetRE, func(arg string) string {
		args := splitTopLevelArgs(arg)
		if len(args) != 3 {
			return "json_set(" + arg + ")"
		}
		path, ok := postgresJSONPath(args[1])
		if !ok {
			return "json_set(" + arg + ")"
		}
		value := strings.TrimSpace(args[2])
		if strings.HasPrefix(value, "'") {
			// An untyped literal has no type to_jsonb could resolve.
			value = "CAST(" + value + " AS text)"
		}
		return "jsonb_set((" + strings.TrimSpace(args[0]) + ")::jsonb, " + path + ", to_jsonb(" + value + "))::text"
	})
}

// translateJSONScalarsMSSQL rewrites json_valid into ISJSON and a single-pair json_set
// into JSON_MODIFY, which takes the same arguments in the same order.
func translateJSONScalarsMSSQL(stmt string) string {
	out := rewriteCall(stmt, jsonValidRE, func(arg string) string {
		return "(ISJSON(" + arg + ") = 1)"
	})
	return rewriteCall(out, jsonSetRE, func(arg string) string {
		args := splitTopLevelArgs(arg)
		if len(args) != 3 {
			return "json_set(" + arg + ")"
		}
		return "JSON_MODIFY(" + strings.TrimSpace(args[0]) + ", " + strings.TrimSpace(args[1]) + ", " + strings.TrimSpace(args[2]) + ")"
	})
}
