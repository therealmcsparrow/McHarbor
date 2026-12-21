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

// jsonTypeRE matches SQLite's json_type(x), which migrations use as `json_type(col) = 'array'`
// to leave a malformed or non-array column alone.
var jsonTypeRE = regexp.MustCompile(`(?i)\bjson_type\s*\(`)

// translateJSONTypePostgres rewrites json_type(x) into json_typeof, guarded by IS JSON so a
// column holding plain text yields NULL instead of a cast error, whatever order AND is evaluated in.
func translateJSONTypePostgres(stmt string) string {
	return rewriteCall(stmt, jsonTypeRE, func(arg string) string {
		return "(CASE WHEN (" + arg + ") IS JSON THEN json_typeof((" + arg + ")::json) END)"
	})
}

// translateJSONTypeMySQL lower-cases JSON_TYPE, which MySQL and MariaDB spell in capitals, and
// guards it with JSON_VALID because both refuse malformed text instead of returning NULL.
func translateJSONTypeMySQL(stmt string) string {
	return rewriteCall(stmt, jsonTypeRE, func(arg string) string {
		return "(CASE WHEN JSON_VALID(" + arg + ") THEN LOWER(JSON_TYPE(" + arg + ")) END)"
	})
}

// translateJSONTypeMSSQL reads the container kind off the first character of valid JSON text,
// since SQL Server has no json_type; a scalar document yields NULL, which no caller matches.
func translateJSONTypeMSSQL(stmt string) string {
	return rewriteCall(stmt, jsonTypeRE, func(arg string) string {
		return "(CASE WHEN ISJSON(" + arg + ") = 1 THEN (CASE LEFT(LTRIM(" + arg +
			"), 1) WHEN '[' THEN 'array' WHEN '{' THEN 'object' END) END)"
	})
}

// jsonExistsRE matches the membership guard the grant migrations write:
// `EXISTS (SELECT 1 FROM json_each(col) WHERE value = 'key')`.
var jsonExistsRE = regexp.MustCompile(`(?is)EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+json_each\(\s*([a-z_][a-z0-9_.]*)\s*\)\s+WHERE\s+value\s*=\s*'([^'"\\]*)'\s*\)`)

// translateJSONExistsMySQL rewrites the membership guard into JSON_CONTAINS. The general
// json_each rewrite is a JSON_TABLE over the outer row, which MariaDB refuses, so without this
// every grant migration guarded this way was skipped on MySQL and MariaDB.
func translateJSONExistsMySQL(stmt string) string {
	return jsonExistsRE.ReplaceAllString(stmt,
		`(CASE WHEN JSON_VALID($1) THEN JSON_CONTAINS($1, '"$2"') ELSE 0 END = 1)`)
}
