// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"errors"
	"strings"
	"testing"
)

// with puts rune r between a and b; the bidi and control runes are built this way so the
// source never holds them literally.
func with(a string, r rune, b string) string { return a + string(r) + b }

// TestCleanRelPathRefusesEveryEscape is the path validation table: the volume root, cleaned
// relative paths, and every way out of the volume or around the parser.
func TestCleanRelPathRefusesEveryEscape(t *testing.T) {
	ok := []struct{ in, want string }{
		{"", ""},
		{".", ""},
		{"a", "a"},
		{"a/b/c.txt", "a/b/c.txt"},
		{"a//b/", "a/b"},
		{"./a/./b", "a/b"},
		{"a b/" + string(rune(0xfc)) + ".txt", "a b/" + string(rune(0xfc)) + ".txt"},
		{strings.Repeat("a", maxFilePathBytes), strings.Repeat("a", maxFilePathBytes)},
	}
	for _, c := range ok {
		got, err := cleanRelPath(c.in)
		if err != nil || got != c.want {
			t.Errorf("cleanRelPath(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	bad := []string{
		"..",
		"../etc/passwd",
		"a/../../b",
		"a/..",
		"a/../b",
		"/",
		"/etc/passwd",
		"\\etc",
		"a\\..\\b",
		"a\x00b",
		"a\nb",
		"a\x7fb",
		with("a", 0x85, "b"),
		with("a", 0x9b, "b"),
		with("invoice", 0x202e, "txt.exe"),
		with("a", 0x2066, "b"),
		with("a", 0x200f, "b"),
		with("a", 0x061c, "b"),
		"\xff\xfe",
		strings.Repeat("a", maxFilePathBytes+1),
		strings.Repeat("a/", 300),
		strings.Repeat("a/", maxPathDepth+1),
	}
	for _, in := range bad {
		if got, err := cleanRelPath(in); !errors.Is(err, ErrFilePathInvalid) {
			t.Errorf("cleanRelPath(%q) = %q, %v; want ErrFilePathInvalid", in, got, err)
		}
	}
}

// TestValidNameIsOneComponent: a new file, folder or rename target is exactly one path element
// with no control or bidirectional characters.
func TestValidNameIsOneComponent(t *testing.T) {
	for _, n := range []string{"a", "a.txt", ".env", "ü b"} {
		if err := validName(n); err != nil {
			t.Errorf("validName(%q) = %v", n, err)
		}
	}
	bad := []string{
		"", ".", "..", "a/b", "/a", "a\\b", "a\x00", "a\tb",
		with("a", 0x90, ""), with("gpj", 0x202e, ".exe"), with("a", 0x2069, ""),
		strings.Repeat("x", 256),
	}
	for _, n := range bad {
		if err := validName(n); !errors.Is(err, ErrFileNameInvalid) {
			t.Errorf("validName(%q) = %v; want ErrFileNameInvalid", n, err)
		}
	}
}

// TestContainerPathStaysUnderTheMount: every validated path lands under the helper's mount.
func TestContainerPathStaysUnderTheMount(t *testing.T) {
	if got := containerPath(""); got != helperMount {
		t.Fatalf("root = %q", got)
	}
	if got := containerPath("a/b"); got != helperMount+"/a/b" {
		t.Fatalf("a/b = %q", got)
	}
}
