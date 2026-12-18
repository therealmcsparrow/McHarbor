// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"errors"
	"regexp"
	"strings"
)

const (
	// EnvImportMaxBytes caps the text one .env import may carry.
	EnvImportMaxBytes = 1 << 20
	// EnvImportMaxVars caps the distinct variables one .env import may carry.
	EnvImportMaxVars = 2000
)

var (
	// ErrEnvImportTooLarge refuses an import above EnvImportMaxBytes.
	ErrEnvImportTooLarge = errors.New("stacks: .env text exceeds the size cap")
	// ErrEnvImportTooMany refuses an import above EnvImportMaxVars variables.
	ErrEnvImportTooMany = errors.New("stacks: .env text exceeds the variable cap")
)

// Diagnostic codes a parse reports; the UI and CLI map them to their own wording.
const (
	envDiagInvalidName      = "invalid_name"
	envDiagMissingEquals    = "missing_equals"
	envDiagUnterminated     = "unterminated_quote"
	envDiagTrailingText     = "trailing_text"
	envDiagInvalidCharacter = "invalid_character"
	envDiagDuplicateKey     = "duplicate_key"
)

var envNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EnvEntry is one variable a .env text defines; Line is where its definition starts.
type EnvEntry struct {
	Key   string
	Value string
	Line  int
}

// EnvDiagnostic is a line-numbered finding: an Error refuses the line, a Warning only notes it.
type EnvDiagnostic struct {
	Line int    `json:"line"`
	Code string `json:"code"`
	Key  string `json:"key,omitempty"`
}

// EnvParse is the outcome of ParseDotEnv. Entries are in first-seen order, a duplicate
// key keeping its first position with its last value.
type EnvParse struct {
	Entries  []EnvEntry
	Warnings []EnvDiagnostic
	Errors   []EnvDiagnostic
	// ErrorTotal and WarningTotal count every finding; Errors and Warnings keep the first
	// EnvImportMaxDiagnostics of each so a hostile text cannot inflate the response.
	ErrorTotal   int
	WarningTotal int
}

// EnvImportMaxDiagnostics caps the findings of each kind a parse or preview returns.
const EnvImportMaxDiagnostics = 100

func (p *EnvParse) addError(d EnvDiagnostic) {
	p.ErrorTotal++
	if len(p.Errors) < EnvImportMaxDiagnostics {
		p.Errors = append(p.Errors, d)
	}
}

func (p *EnvParse) addWarning(d EnvDiagnostic) {
	p.WarningTotal++
	if len(p.Warnings) < EnvImportMaxDiagnostics {
		p.Warnings = append(p.Warnings, d)
	}
}

// ParseDotEnv reads .env text strictly: comments, export, quotes with escapes in double
// quotes, multiline quoted values, empty values and duplicate keys (last wins, warned).
// ${VAR} stays literal. A bad line is reported with its number and skipped; only the
// size and variable caps fail the whole parse.
func ParseDotEnv(data []byte) (*EnvParse, error) {
	if len(data) > EnvImportMaxBytes {
		return nil, ErrEnvImportTooLarge
	}
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	out := &EnvParse{}
	index := map[string]int{}
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		raw := lines[i]
		// Only the left side is trimmed: trailing spaces on the first line of a quoted
		// multiline value belong to the value.
		line := strings.TrimLeft(raw, " \t")
		if trimmed := strings.TrimSpace(line); trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t")) {
			line = strings.TrimLeft(rest, " \t")
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			out.addError(EnvDiagnostic{Line: lineNo, Code: envDiagMissingEquals})
			continue
		}
		key := strings.TrimSpace(line[:eq])
		if !envNameRe.MatchString(key) {
			out.addError(EnvDiagnostic{Line: lineNo, Code: envDiagInvalidName})
			continue
		}
		rest := strings.TrimLeft(line[eq+1:], " \t")

		value, consumed, code := parseEnvValue(rest, lines, i)
		if code != "" {
			out.addError(EnvDiagnostic{Line: lineNo, Code: code, Key: key})
			if code == envDiagUnterminated {
				break // an open quote swallows the rest of the text
			}
			// The whole quoted span is consumed even when it is refused, so a line inside
			// a multiline value is never read as a variable of its own.
			i += consumed
			continue
		}
		i += consumed

		if at, dup := index[key]; dup {
			out.Entries[at].Value = value
			out.addWarning(EnvDiagnostic{Line: lineNo, Code: envDiagDuplicateKey, Key: key})
			continue
		}
		if len(out.Entries) >= EnvImportMaxVars {
			return nil, ErrEnvImportTooMany
		}
		index[key] = len(out.Entries)
		out.Entries = append(out.Entries, EnvEntry{Key: key, Value: value, Line: lineNo})
	}
	return out, nil
}

// parseEnvValue reads the value that starts rest on lines[at]. It returns the value, how
// many extra lines a multiline quote consumed, and a diagnostic code when it is refused.
func parseEnvValue(rest string, lines []string, at int) (string, int, string) {
	if rest == "" {
		return "", 0, ""
	}
	bad := strings.ContainsRune(rest, 0)
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		if bad {
			return "", 0, envDiagInvalidCharacter
		}
		if cut := indexInlineComment(rest); cut >= 0 {
			rest = rest[:cut]
		}
		return strings.TrimSpace(rest), 0, ""
	}

	var b strings.Builder
	cur := rest[1:]
	extra := 0
	for {
		for j := 0; j < len(cur); j++ {
			c := cur[j]
			if quote == '"' && c == '\\' && j+1 < len(cur) {
				j++
				switch cur[j] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"', '\\', '$':
					b.WriteByte(cur[j])
				default:
					b.WriteByte('\\')
					b.WriteByte(cur[j])
				}
				continue
			}
			if c == quote {
				if bad {
					return "", extra, envDiagInvalidCharacter
				}
				tail := strings.TrimSpace(cur[j+1:])
				if tail != "" && !strings.HasPrefix(tail, "#") {
					return "", extra, envDiagTrailingText
				}
				return b.String(), extra, ""
			}
			b.WriteByte(c)
		}
		if at+extra+1 >= len(lines) {
			return "", extra, envDiagUnterminated
		}
		extra++
		b.WriteByte('\n')
		cur = lines[at+extra]
		if strings.ContainsRune(cur, 0) {
			bad = true
		}
	}
}

// indexInlineComment finds a " #" or "\t#" that starts a trailing comment on an unquoted value.
func indexInlineComment(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] == '#' && (s[i-1] == ' ' || s[i-1] == '\t') {
			return i
		}
	}
	return -1
}
