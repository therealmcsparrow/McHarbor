// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"errors"
	"path"
	"strings"
	"unicode/utf8"
)

// maxFilePathBytes bounds a path inside a volume, the same 512 the data-root browser uses.
const maxFilePathBytes = 512

// maxPathDepth bounds the components of a path, because every component is one stat call.
const maxPathDepth = 64

// maxNameBytes is the longest single file name Linux file systems accept.
const maxNameBytes = 255

// helperMount is where the helper container mounts the volume; every path the daemon sees
// starts here.
const helperMount = "/v"

// ErrFilePathInvalid refuses a path that is absolute, climbs out with "..", carries a NUL, a
// control character, a backslash or invalid UTF-8, or is too long or too deep.
var ErrFilePathInvalid = errors.New("volumes: invalid path inside the volume")

// ErrFileNameInvalid refuses a new name that is not exactly one path element.
var ErrFileNameInvalid = errors.New("volumes: invalid file name")

// cleanRelPath validates p as a path relative to the volume root and returns it cleaned; "" is
// the root. It refuses rather than repairs: "a/../b" is an error, not "b".
func cleanRelPath(p string) (string, error) {
	if len(p) > maxFilePathBytes || !utf8.ValidString(p) || strings.HasPrefix(p, "/") {
		return "", ErrFilePathInvalid
	}
	for _, r := range p {
		if forbiddenRune(r) {
			return "", ErrFilePathInvalid
		}
	}
	parts := strings.Split(p, "/")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			return "", ErrFilePathInvalid
		}
		kept = append(kept, part)
	}
	if len(kept) > maxPathDepth {
		return "", ErrFilePathInvalid
	}
	return path.Join(kept...), nil
}

// validName checks a name for a new file, a new folder or a rename target.
func validName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > maxNameBytes || !utf8.ValidString(name) {
		return ErrFileNameInvalid
	}
	for _, r := range name {
		if r == '/' || forbiddenRune(r) {
			return ErrFileNameInvalid
		}
	}
	return nil
}

// forbiddenRune refuses the backslash, C0 and C1 control characters and DEL, and the
// bidirectional marks and overrides that make "invoice‮exe.txt" render as "invoicetxt.exe".
func forbiddenRune(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f, r == '\\':
		return true
	case r == 0x061c, r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}

// containerPath is rel as the helper container sees it.
func containerPath(rel string) string {
	if rel == "" {
		return helperMount
	}
	return helperMount + "/" + rel
}

// parentOf splits a cleaned, non-root rel into its folder and its last element.
func parentOf(rel string) (string, string) {
	dir, base := path.Split(rel)
	return strings.TrimSuffix(dir, "/"), base
}
