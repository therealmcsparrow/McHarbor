// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ErrInvalidTagTemplate reports a tag template that cannot render to a Docker tag.
var ErrInvalidTagTemplate = errors.New("invalid tag template")

// TagVars are the values a tag template may name.
type TagVars struct {
	Commit string
	Ref    string
	Date   time.Time
}

// maxTagTemplates bounds how many tags one build pushes.
const maxTagTemplates = 10

// dockerTag is the distribution spec's tag grammar.
var dockerTag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// literalTagChars is what a template may hold outside its placeholders; the
// check runs before rendering so a typo fails at save time, not at 3 a.m.
var literalTagChars = regexp.MustCompile(`^[A-Za-z0-9_.-]*$`)

// unsafeRefChars is everything a ref may hold that a tag may not.
var unsafeRefChars = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// RenderTag fills one template. Unknown placeholders, unbalanced braces and any
// character a tag may not hold are refused rather than silently dropped.
func RenderTag(tmpl string, vars TagVars) (string, error) {
	tmpl = strings.TrimSpace(tmpl)
	if tmpl == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidTagTemplate)
	}
	var out strings.Builder
	rest := tmpl
	for rest != "" {
		open := strings.Index(rest, "{{")
		closeIdx := strings.Index(rest, "}}")
		if open < 0 {
			if closeIdx >= 0 || strings.ContainsAny(rest, "{}") {
				return "", fmt.Errorf("%w: unbalanced braces in %q", ErrInvalidTagTemplate, tmpl)
			}
			if !literalTagChars.MatchString(rest) {
				return "", fmt.Errorf("%w: %q holds a character a tag cannot", ErrInvalidTagTemplate, tmpl)
			}
			out.WriteString(rest)
			break
		}
		literal := rest[:open]
		if strings.ContainsAny(literal, "{}") || !literalTagChars.MatchString(literal) {
			return "", fmt.Errorf("%w: %q holds a character a tag cannot", ErrInvalidTagTemplate, tmpl)
		}
		out.WriteString(literal)
		end := strings.Index(rest[open:], "}}")
		if end < 0 {
			return "", fmt.Errorf("%w: unbalanced braces in %q", ErrInvalidTagTemplate, tmpl)
		}
		name := strings.TrimSpace(rest[open+2 : open+end])
		value, err := tagVar(name, vars)
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidTagTemplate, err)
		}
		out.WriteString(value)
		rest = rest[open+end+2:]
	}
	tag := out.String()
	if !dockerTag.MatchString(tag) {
		return "", fmt.Errorf("%w: %q renders to %q, which is not a valid tag", ErrInvalidTagTemplate, tmpl, tag)
	}
	return tag, nil
}

func tagVar(name string, vars TagVars) (string, error) {
	switch name {
	case "commit":
		return sanitizeTagPart(vars.Commit), nil
	case "short_commit":
		c := sanitizeTagPart(vars.Commit)
		if len(c) > 7 {
			c = c[:7]
		}
		return c, nil
	case "date":
		d := vars.Date
		if d.IsZero() {
			d = time.Now().UTC()
		}
		return d.UTC().Format("20060102"), nil
	case "ref":
		return sanitizeTagPart(strings.TrimPrefix(strings.TrimPrefix(vars.Ref, "refs/heads/"), "refs/tags/")), nil
	default:
		return "", fmt.Errorf("unknown placeholder {{%s}}", name)
	}
}

// sanitizeTagPart turns a ref such as feature/login into feature-login; a value
// that sanitises to nothing still fails the final tag check.
func sanitizeTagPart(s string) string {
	return strings.Trim(unsafeRefChars.ReplaceAllString(s, "-"), "-.")
}

// RenderTags renders every template against repository, deduplicating the
// result, and fails on the first template that does not render.
func RenderTags(repository string, templates []string, vars TagVars) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(templates))
	for _, t := range templates {
		tag, err := RenderTag(t, vars)
		if err != nil {
			return nil, err
		}
		ref := repository + ":" + tag
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out, nil
}

// ValidateTagTemplates checks templates at save time with sample values, so a
// template that can never render is refused before any build runs.
func ValidateTagTemplates(templates []string) error {
	if len(templates) == 0 {
		return fmt.Errorf("%w: at least one tag is required", ErrInvalidTagTemplate)
	}
	if len(templates) > maxTagTemplates {
		return fmt.Errorf("%w: at most %d tags", ErrInvalidTagTemplate, maxTagTemplates)
	}
	sample := TagVars{Commit: "0123456789abcdef0123456789abcdef01234567", Ref: "main", Date: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	for _, t := range templates {
		if _, err := RenderTag(t, sample); err != nil {
			return err
		}
	}
	return nil
}
