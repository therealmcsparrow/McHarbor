// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// portainerData is what the import reads from a Portainer database.
type portainerData struct {
	Version    string
	Stacks     []portainerStack
	Registries []portainerRegistry
	Endpoints  []portainerEndpoint
}

// workflowBuckets are where a newer Portainer may keep a stack's Git source once GitConfig on the
// stack is deprecated. Their names were not confirmed against a release, so the reader looks for
// the record by id in each and accepts whichever holds a repository URL.
var workflowBuckets = []string{"workflows", "sources", "git_sources"}

// storeDecoder turns a stored value into JSON bytes, decrypting it when the store is encrypted.
type storeDecoder func([]byte) ([]byte, error)

// readStore opens the store read-only and reads stacks, registries and endpoints. It runs only
// in the child process (portainer_child.go), after validateBoltFile accepted every page, because
// a hostile page can still fault or loop inside bbolt where no recover reaches.
func readStore(path, secret string) (*portainerData, error) {
	if err := validateBoltFile(path); err != nil {
		return nil, err
	}
	db, err := bolt.Open(path, 0o600, &bolt.Options{ReadOnly: true, Timeout: time.Second})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDatabaseCorrupt, err)
	}
	defer func() { closeutil.Report(db.Close(), "portainer database") }()
	out := &portainerData{}
	err = db.View(func(tx *bolt.Tx) error {
		decode, err := decoderFor(tx, secret)
		if err != nil {
			return err
		}
		if out.Version, err = storeVersion(tx, decode); err != nil {
			return err
		}
		if err := checkPortainerVersion(out.Version); err != nil {
			return err
		}
		if err := eachRecord(tx, "stacks", decode, func(b []byte) error {
			var s portainerStack
			if err := json.Unmarshal(b, &s); err != nil {
				return fmt.Errorf("%w: a stack record", ErrDatabaseCorrupt)
			}
			out.Stacks = append(out.Stacks, s)
			return nil
		}); err != nil {
			return err
		}
		if len(out.Stacks) > maxStacks {
			return ErrTooManyStacks
		}
		if err := eachRecord(tx, "registries", decode, func(b []byte) error {
			var r portainerRegistry
			if err := json.Unmarshal(b, &r); err != nil {
				return fmt.Errorf("%w: a registry record", ErrDatabaseCorrupt)
			}
			out.Registries = append(out.Registries, r)
			return nil
		}); err != nil {
			return err
		}
		if err := eachRecord(tx, "endpoints", decode, func(b []byte) error {
			var e portainerEndpoint
			if err := json.Unmarshal(b, &e); err != nil {
				return fmt.Errorf("%w: an endpoint record", ErrDatabaseCorrupt)
			}
			out.Endpoints = append(out.Endpoints, e)
			return nil
		}); err != nil {
			return err
		}
		fillWorkflowGit(tx, decode, out.Stacks)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// decoderFor returns the value decoder: identity for a plain store, and for an encrypted one the
// key the secret stands for, checked against the version record before anything else is read.
func decoderFor(tx *bolt.Tx, secret string) (storeDecoder, error) {
	if secret == "" {
		return func(b []byte) ([]byte, error) { return b, nil }, nil
	}
	probe := firstValue(tx, "version")
	if probe == nil {
		probe = firstValue(tx, "stacks")
	}
	if probe == nil {
		return nil, ErrNoDatabase
	}
	for _, key := range storeKeys(secret) {
		block, err := aes.NewCipher(key)
		if err != nil {
			continue
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			continue
		}
		if _, err := openStoreValue(aead, probe); err == nil {
			return func(b []byte) ([]byte, error) { return openStoreValue(aead, b) }, nil
		}
	}
	return nil, ErrWrongSecretKey
}

// firstValue returns the first value of a bucket, or nil.
func firstValue(tx *bolt.Tx, bucket string) []byte {
	b := tx.Bucket([]byte(bucket))
	if b == nil {
		return nil
	}
	_, v := b.Cursor().First()
	return v
}

// eachRecord decodes every value of a bucket; a missing bucket is an empty one.
func eachRecord(tx *bolt.Tx, bucket string, decode storeDecoder, fn func([]byte) error) error {
	b := tx.Bucket([]byte(bucket))
	if b == nil {
		return nil
	}
	count := 0
	return b.ForEach(func(_, v []byte) error {
		if v == nil {
			return nil
		}
		count++
		if count > maxArchiveEntries {
			return ErrArchiveTooManyEntries
		}
		plain, err := decode(v)
		if err != nil {
			return err
		}
		return fn(plain)
	})
}

// storeVersion reads the version record: SchemaVersion in the JSON VERSION key on newer stores,
// the integer DB_VERSION on older 2.x ones (25 and up is 2.x).
func storeVersion(tx *bolt.Tx, decode storeDecoder) (string, error) {
	b := tx.Bucket([]byte("version"))
	if b == nil {
		return "", fmt.Errorf("%w: no version record", ErrUnsupportedVersion)
	}
	if v := b.Get([]byte("VERSION")); v != nil {
		plain, err := decode(v)
		if err != nil {
			return "", err
		}
		var rec struct {
			SchemaVersion string `json:"SchemaVersion"`
		}
		if json.Unmarshal(plain, &rec) == nil && rec.SchemaVersion != "" {
			return rec.SchemaVersion, nil
		}
	}
	if v := b.Get([]byte("DB_VERSION")); v != nil {
		plain, err := decode(v)
		if err != nil {
			return "", err
		}
		n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(string(plain)), `"`))
		if err != nil {
			return "", fmt.Errorf("%w: unreadable DB_VERSION", ErrUnsupportedVersion)
		}
		if n >= 25 && n < 1000 {
			return "2.x (schema " + strconv.Itoa(n) + ")", nil
		}
		return "", fmt.Errorf("%w: Portainer database schema %d", ErrUnsupportedVersion, n)
	}
	return "", fmt.Errorf("%w: no version record", ErrUnsupportedVersion)
}

// fillWorkflowGit fills GitConfig for a stack whose repository moved to a workflow record.
func fillWorkflowGit(tx *bolt.Tx, decode storeDecoder, stacks []portainerStack) {
	for i := range stacks {
		s := &stacks[i]
		if s.GitConfig != nil || s.WorkflowID == 0 {
			continue
		}
		for _, name := range workflowBuckets {
			b := tx.Bucket([]byte(name))
			if b == nil {
				continue
			}
			key := make([]byte, 8)
			for k, id := 0, s.WorkflowID; k < 8; k++ {
				key[7-k] = byte(id >> (8 * k))
			}
			v := b.Get(key)
			if v == nil {
				continue
			}
			plain, err := decode(v)
			if err != nil {
				continue
			}
			var rec any
			if json.Unmarshal(plain, &rec) != nil {
				continue
			}
			if g := findGit(rec, 0); g != nil {
				s.GitConfig = g
				break
			}
		}
	}
}

// findGit looks for an object carrying URL and ReferenceName anywhere in a decoded record.
func findGit(v any, depth int) *portainerGit {
	if depth > 6 {
		return nil
	}
	switch t := v.(type) {
	case map[string]any:
		if u, ok := t["URL"].(string); ok && u != "" {
			if _, ok := t["ReferenceName"]; ok {
				g := &portainerGit{URL: u}
				g.ReferenceName, _ = t["ReferenceName"].(string)
				g.ConfigFilePath, _ = t["ConfigFilePath"].(string)
				g.ConfigHash, _ = t["ConfigHash"].(string)
				if a, ok := t["Authentication"].(map[string]any); ok && a != nil {
					g.Authentication = &struct{ Username string }{}
					g.Authentication.Username, _ = a["Username"].(string)
				}
				return g
			}
		}
		for _, child := range t {
			if g := findGit(child, depth+1); g != nil {
				return g
			}
		}
	case []any:
		for _, child := range t {
			if g := findGit(child, depth+1); g != nil {
				return g
			}
		}
	}
	return nil
}
