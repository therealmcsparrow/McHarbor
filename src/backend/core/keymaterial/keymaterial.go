// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package keymaterial resolves McHarbor's root secrets, Docker secret files before environment
// variables, and parses 32-byte keys with the one rule the master key and the backup key share.
package keymaterial

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// KeyLength is the size of every AES-256 key this package parses.
const KeyLength = 32

// SecretsDir is where Docker, Compose, Swarm and the usual Kubernetes manifests mount secrets.
const SecretsDir = "/run/secrets"

// ErrInvalidKey is returned when key material is none of the three accepted encodings.
var ErrInvalidKey = errors.New("key must be 32 raw bytes, 64 hex characters, or base64-encoded 32 bytes")

// ErrSourceConflict is returned when two sources of one secret disagree; picking one silently
// would hide which value a node actually runs with.
var ErrSourceConflict = errors.New("a secret is given by more than one source")

// ErrEmptyFile is returned when a secret file is empty, which would otherwise start McHarbor
// with a generated key that no other node shares.
var ErrEmptyFile = errors.New("secret file is empty")

// Parse decodes a 32-byte key given as base64, 64 hex characters or 32 raw bytes, trimming
// surrounding whitespace. Base64 is tried first, so a value that worked before keeps its bytes.
func Parse(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) == KeyLength {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == KeyLength {
		return decoded, nil
	}
	if len(data) == KeyLength {
		return append([]byte(nil), data...), nil
	}
	if len(trimmed) == KeyLength {
		return []byte(trimmed), nil
	}
	return nil, ErrInvalidKey
}

// SameKey reports whether a and b encode the same key, comparing the raw text when either
// does not parse, so two sources holding one key in different encodings do not conflict.
func SameKey(a, b string) bool {
	ka, errA := Parse([]byte(a))
	kb, errB := Parse([]byte(b))
	if errA != nil || errB != nil {
		return strings.TrimSpace(a) == strings.TrimSpace(b)
	}
	return bytes.Equal(ka, kb)
}

// Kind says what sort of source a secret came from.
type Kind string

// The kinds of source, in the order Resolve prefers them.
const (
	KindNone       Kind = ""
	KindSecretFile Kind = "secret_file"
	KindFile       Kind = "file"
	KindEnv        Kind = "env"
)

// Origin names where a resolved secret came from; it never carries the value, so it is safe
// to log and to show on a status page.
type Origin struct {
	Kind Kind
	// Var is the variable that gave the value or the path; empty for the default secret file.
	Var string
	// Path is the file that was read; empty for an environment variable.
	Path string
}

// String renders the origin for a log line or an error.
func (o Origin) String() string {
	switch o.Kind {
	case KindSecretFile:
		return o.Path
	case KindFile:
		return o.Var + "=" + o.Path
	case KindEnv:
		return o.Var
	}
	return "none"
}

// FileSource is a variable whose value is the path of a file holding the secret.
type FileSource struct {
	Var  string
	Path string
}

// Spec describes one secret: its default secret file, its _FILE variables in order and its
// deprecated value variable.
type Spec struct {
	// Name is the value variable, such as ENCRYPTION_KEY; its _FILE twin conflicts with it.
	Name string
	// Value is Name's value; blank means unset.
	Value string
	// DefaultFile is read first when it exists, normally a path under SecretsDir; empty means none.
	DefaultFile string
	// Files are read in order after DefaultFile; a set path must name a readable, non-empty file.
	Files []FileSource
	// Equal decides whether two sources agree; nil compares the trimmed text.
	Equal func(a, b string) bool
}

// Deprecation is a secret given through an environment variable, which a Docker secret
// file should replace.
type Deprecation struct {
	Var string
	// Use is the secret file that replaces Var.
	Use string
}

// Resolved is the outcome of Resolve.
type Resolved struct {
	Value  string
	Origin Origin
	// Shadowed are the other sources that were set and agree with Value.
	Shadowed []Origin
}

// Deprecation returns the environment variable this secret was given through, winning or
// shadowed, and whether there was one.
func (r Resolved) Deprecation(spec Spec) (Deprecation, bool) {
	for _, o := range append([]Origin{r.Origin}, r.Shadowed...) {
		if o.Kind == KindEnv {
			return Deprecation{Var: o.Var, Use: spec.DefaultFile}, true
		}
	}
	return Deprecation{}, false
}

// readFile is a test seam.
var readFile = os.ReadFile

type candidate struct {
	origin Origin
	value  string
}

// Resolve picks the first source of spec that is set — the default secret file, then each
// _FILE variable, then the value variable — and refuses one that disagrees with a later source.
// A zero Resolved with a nil error means nothing was set.
func Resolve(spec Spec) (Resolved, error) {
	if strings.TrimSpace(spec.Value) != "" {
		for _, f := range spec.Files {
			if f.Var == spec.Name+"_FILE" && strings.TrimSpace(f.Path) != "" {
				return Resolved{}, fmt.Errorf("%s and %s_FILE are both set, keep one: %w", spec.Name, spec.Name, ErrSourceConflict)
			}
		}
	}
	candidates, err := collect(spec)
	if err != nil {
		return Resolved{}, err
	}
	if len(candidates) == 0 {
		return Resolved{}, nil
	}
	equal := spec.Equal
	if equal == nil {
		equal = func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	}
	out := Resolved{Value: candidates[0].value, Origin: candidates[0].origin}
	for _, c := range candidates[1:] {
		if !equal(out.Value, c.value) {
			return Resolved{}, fmt.Errorf("%s: %s and %s hold different values, keep one: %w", spec.Name, out.Origin, c.origin, ErrSourceConflict)
		}
		out.Shadowed = append(out.Shadowed, c.origin)
	}
	return out, nil
}

// collect reads every set source of spec, in preference order.
func collect(spec Spec) ([]candidate, error) {
	var out []candidate
	if spec.DefaultFile != "" {
		value, found, err := readDefault(spec.DefaultFile)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", spec.Name, err)
		}
		if found {
			out = append(out, candidate{origin: Origin{Kind: KindSecretFile, Path: spec.DefaultFile}, value: value})
		}
	}
	for _, f := range spec.Files {
		path := strings.TrimSpace(f.Path)
		if path == "" {
			continue
		}
		raw, err := readFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s %s: %w", f.Var, path, err)
		}
		value := strings.TrimSpace(string(raw))
		if value == "" {
			return nil, fmt.Errorf("%s %s: %w", f.Var, path, ErrEmptyFile)
		}
		out = append(out, candidate{origin: Origin{Kind: KindFile, Var: f.Var, Path: filepath.Clean(path)}, value: value})
	}
	if strings.TrimSpace(spec.Value) != "" {
		out = append(out, candidate{origin: Origin{Kind: KindEnv, Var: spec.Name}, value: spec.Value})
	}
	return out, nil
}

// readDefault reads the default secret file; a missing file is not an error, since most
// installs mount none, but an unreadable or empty one is, because it was mounted on purpose.
func readDefault(path string) (string, bool, error) {
	raw, err := readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading %s: %w", path, err)
	}
	value := strings.TrimSpace(string(raw))
	if value == "" {
		return "", false, fmt.Errorf("%s: %w", path, ErrEmptyFile)
	}
	return value, true, nil
}

// DefaultPath returns the default secret file called name under dir, or "" when dir is empty.
func DefaultPath(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Join(dir, name))
}
