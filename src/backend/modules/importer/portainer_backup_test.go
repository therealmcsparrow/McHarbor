// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/scrypt"
)

const backupPassword = "correct horse battery staple"

type fixtureDB struct {
	version    map[string]string
	stacks     []map[string]any
	registries []map[string]any
	endpoints  []map[string]any
	workflows  map[int]map[string]any
	sources    map[int]map[string]any
	// secret, when set, encrypts every value the way an encrypted Portainer store does.
	secret string
}

func idKey(id int) []byte {
	k := make([]byte, 8)
	binary.BigEndian.PutUint64(k, uint64(id))
	return k
}

func (f fixtureDB) build(t testing.TB) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "portainer.db")
	db, err := bolt.Open(p, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	seal := func(b []byte) []byte {
		if f.secret == "" {
			return b
		}
		key := sha256.Sum256([]byte(f.secret))
		block, err := aes.NewCipher(key[:])
		if err != nil {
			t.Fatal(err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			t.Fatal(err)
		}
		nonce := make([]byte, gcm.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			t.Fatal(err)
		}
		return gcm.Seal(nonce, nonce, b, nil)
	}
	put := func(tx *bolt.Tx, bucket string, key []byte, v any) {
		b, err := tx.CreateBucketIfNotExists([]byte(bucket))
		if err != nil {
			t.Fatal(err)
		}
		raw, ok := v.([]byte)
		if !ok {
			if raw, err = json.Marshal(v); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.Put(key, seal(raw)); err != nil {
			t.Fatal(err)
		}
	}
	err = db.Update(func(tx *bolt.Tx) error {
		for k, v := range f.version {
			put(tx, "version", []byte(k), []byte(v))
		}
		for _, s := range f.stacks {
			put(tx, "stacks", idKey(s["Id"].(int)), s)
		}
		for _, r := range f.registries {
			put(tx, "registries", idKey(r["Id"].(int)), r)
		}
		for _, e := range f.endpoints {
			put(tx, "endpoints", idKey(e["Id"].(int)), e)
		}
		for id, w := range f.workflows {
			put(tx, "workflows", idKey(id), w)
		}
		for id, src := range f.sources {
			put(tx, "sources", idKey(id), src)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func standardDB() fixtureDB {
	return fixtureDB{
		version: map[string]string{"VERSION": `{"SchemaVersion":"2.21.4","Edition":1}`},
		stacks: []map[string]any{
			{"Id": 1, "Name": "web", "Type": 2, "EndpointId": 1, "EntryPoint": "docker-compose.yml", "StackFileVersion": 2,
				"Env": []map[string]string{{"name": "API_TOKEN", "value": "tok-123"}}},
			{"Id": 2, "Name": "repo", "Type": 2, "EndpointId": 1, "EntryPoint": "docker-compose.yml",
				"GitConfig": map[string]any{"URL": "https://git.example/r.git", "ReferenceName": "refs/heads/main", "ConfigFilePath": "docker-compose.yml", "ConfigHash": "abc123"}},
			{"Id": 3, "Name": "newgit", "Type": 2, "EndpointId": 1, "EntryPoint": "docker-compose.yml", "WorkflowID": 9},
			{"Id": 4, "Name": "swarmy", "Type": 1, "EndpointId": 1},
		},
		registries: []map[string]any{{"Id": 1, "Name": "private", "URL": "reg.example", "Username": "u", "Password": "regpass", "Authentication": true}},
		endpoints:  []map[string]any{{"Id": 1, "Name": "local", "Type": 1}},
		workflows: map[int]map[string]any{9: {"id": 9, "artifacts": []map[string]any{
			{"stackId": 99, "files": []map[string]any{{"sourceId": 6, "path": "other.yml", "ref": "refs/heads/x", "hash": "zzz"}}},
			{"stackId": 3, "files": []map[string]any{{"sourceId": 5, "path": "c.yml", "ref": "refs/heads/dev", "hash": "h1"}}},
		}}},
		sources: map[int]map[string]any{
			5: {"id": 5, "type": 1, "git": map[string]any{"URL": "https://git.example/new.git", "Authentication": map[string]any{"Username": "bob", "Password": "git-pw"}}},
			6: {"id": 6, "type": 1, "git": map[string]any{"URL": "https://git.example/other.git"}},
		},
	}
}

type archiveFile struct{ name, body string }

func targz(t *testing.T, files ...archiveFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Size: int64(len(f.body)), Mode: 0o600}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func standardArchive(t *testing.T, prefix string, db []byte, dbName string) []byte {
	return targz(t,
		archiveFile{prefix + dbName, string(db)},
		archiveFile{prefix + "export-1700000000.json", "{}"},
		archiveFile{prefix + "compose/1/docker-compose.yml", "services:\n  web:\n    image: nginx:current\n"},
		archiveFile{prefix + "compose/1/docker-compose.yml.bak", "ignored"},
		archiveFile{prefix + "compose/1/v2/docker-compose.yml", "services:\n  web:\n    image: nginx:v2\n"},
		archiveFile{prefix + "compose/2/docker-compose.yml", "services:\n  repo:\n    image: repo\n"},
		archiveFile{prefix + "compose/3/c.yml", "services:\n  ng:\n    image: ng\n"},
		archiveFile{prefix + "portainer.key", "PRIVATE KEY"},
	)
}

// Portainer's three writers, reproduced from api/crypto/aes.go for fixtures.
func encryptGCM(t *testing.T, plain []byte, pass string) []byte {
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(argon2.IDKey([]byte(pass), salt, 3, 12*1024, 1, 32))
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	out := append(append([]byte(gcmHeader), salt...), nonce...)
	for off := 0; off < len(plain); off += gcmBlockSize {
		end := min(off+gcmBlockSize, len(plain))
		out = gcm.Seal(out, nonce, plain[off:end], nil)
		incrementNonce(nonce)
	}
	return out
}

func encryptFIPS(t *testing.T, plain []byte, pass string) []byte {
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	key, err := pbkdf2.Key(sha256.New, pass, salt, fipsIterations, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	out := append([]byte(gcmFIPSHeader), salt...)
	for off := 0; off < len(plain); off += gcmFIPSBlockSize {
		end := min(off+gcmFIPSBlockSize, len(plain))
		out = append(out, gcm.Seal(nil, nil, plain[off:end], nil)...)
	}
	return out
}

func encryptLegacy(t *testing.T, plain []byte, pass string) []byte {
	key, err := scrypt.Key([]byte(pass), nil, 32768, 8, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	r := &ofbReader{r: bytes.NewReader(plain), block: block, stream: make([]byte, aes.BlockSize), used: aes.BlockSize}
	if _, err := io.Copy(&out, r); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func scanBackup(t *testing.T, data []byte, in ScanInput) (*Staged, error) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "upload")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	in.BackupPath = p
	st, err := portainerBackupSource{tmpDir: filepath.Join(dir, "tmp")}.Scan(context.Background(), in)
	left, gerr := filepath.Glob(filepath.Join(dir, "tmp", "*"))
	if gerr != nil {
		t.Fatal(gerr)
	}
	if len(left) != 0 {
		t.Fatalf("the database temp file must be removed, found %v", left)
	}
	return st, err
}

func byName(st *Staged) map[string]StagedItem {
	out := map[string]StagedItem{}
	for _, it := range st.Items {
		out[it.Name] = it
	}
	return out
}

// TestBackupLayoutsAndFormats: plain, GCM, FIPS and legacy files, each with entries at the root,
// under a leading "/" and inside one wrapper folder, all read the same stacks.
func TestBackupLayoutsAndFormats(t *testing.T) {
	db := standardDB().build(t)
	for _, prefix := range []string{"", "/", "portainer-backup_2024-01-01/"} {
		archive := standardArchive(t, prefix, db, "portainer.db")
		formats := map[string][]byte{"plain": archive, "gcm": encryptGCM(t, archive, backupPassword)}
		if prefix == "" {
			formats["fips"] = encryptFIPS(t, archive, backupPassword)
			formats["legacy"] = encryptLegacy(t, archive, backupPassword)
		}
		for name, data := range formats {
			st, err := scanBackup(t, data, ScanInput{Password: backupPassword})
			if err != nil {
				t.Fatalf("%s %q: %v", name, prefix, err)
			}
			items := byName(st)
			if !strings.Contains(items["web"].Compose, "nginx:current") {
				t.Fatalf("%s %q: the flat file is current, not the v2 folder: %q", name, prefix, items["web"].Compose)
			}
			if !strings.Contains(items["web"].Env, "API_TOKEN=tok-123") {
				t.Fatalf("%s: env comes from the database record: %q", name, items["web"].Env)
			}
			if !strings.Contains(items["repo"].Compose, "image: repo") || items["repo"].Git == nil || items["repo"].Git.Commit != "abc123" {
				t.Fatalf("%s: git stack: %+v", name, items["repo"])
			}
			if g := items["newgit"].Git; g == nil || g.URL != "https://git.example/new.git" || g.Branch != "refs/heads/dev" || g.Path != "c.yml" ||
				g.Commit != "h1" || g.Username != "bob" || !g.HasCredentials || items["newgit"].GitPassword != "git-pw" || !strings.Contains(items["newgit"].Compose, "ng") {
				t.Fatalf("%s: workflow-held git source: %+v", name, items["newgit"])
			}
			if items["swarmy"].SkipReason != "" || items["swarmy"].StackType != StackSwarm {
				t.Fatalf("%s: a swarm stack is staged for a stack-import plugin", name)
			}
			reg := items["private"].Registry
			if reg == nil || reg.NeedsPassword || reg.Password != "regpass" {
				t.Fatalf("%s: a backup registry carries its password: %+v", name, reg)
			}
		}
	}
}

// TestBackupWrongPasswordInEveryFormat: each format refuses a wrong or missing password with
// a typed error, including the legacy one that cannot authenticate.
func TestBackupWrongPasswordInEveryFormat(t *testing.T) {
	archive := standardArchive(t, "", standardDB().build(t), "portainer.db")
	for name, data := range map[string][]byte{
		"gcm":    encryptGCM(t, archive, backupPassword),
		"fips":   encryptFIPS(t, archive, backupPassword),
		"legacy": encryptLegacy(t, archive, backupPassword),
	} {
		if _, err := scanBackup(t, data, ScanInput{Password: "wrong"}); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("%s wrong password: %v", name, err)
		}
		if _, err := scanBackup(t, data, ScanInput{}); !errors.Is(err, ErrPasswordRequired) {
			t.Fatalf("%s no password: %v", name, err)
		}
	}
}

// TestEncryptedStoreNeedsTheSecretKey: portainer.edb without the key is refused with a message
// pointing at the API import; with the right key it reads; a wrong key and both files are refused.
func TestEncryptedStoreNeedsTheSecretKey(t *testing.T) {
	f := standardDB()
	f.secret = "my-portainer-secret\n"
	edb := f.build(t)
	archive := standardArchive(t, "", edb, "portainer.edb")
	if _, err := scanBackup(t, archive, ScanInput{}); !errors.Is(err, ErrEncryptedStore) {
		t.Fatalf("no key: %v", err)
	}
	if _, err := scanBackup(t, archive, ScanInput{SecretKey: "nope"}); !errors.Is(err, ErrWrongSecretKey) {
		t.Fatalf("wrong key: %v", err)
	}
	for _, key := range []string{"my-portainer-secret\n", "my-portainer-secret"} {
		st, err := scanBackup(t, archive, ScanInput{SecretKey: key})
		if err != nil {
			t.Fatalf("key %q: %v", key, err)
		}
		if byName(st)["private"].Registry.Password != "regpass" {
			t.Fatal("the decrypted registry must carry its password")
		}
	}
	both := targz(t, archiveFile{"portainer.db", string(standardDB().build(t))}, archiveFile{"portainer.edb", string(edb)})
	if _, err := scanBackup(t, both, ScanInput{SecretKey: "x"}); !errors.Is(err, ErrInconsistentStore) {
		t.Fatalf("both stores: %v", err)
	}
}

// TestBackupRefusesBrokenAndHostileInput: a malformed database, a truncated archive, a missing
// database, an unknown version and a bomb each end in their typed error, never a panic.
func TestBackupRefusesBrokenAndHostileInput(t *testing.T) {
	garbage := bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 4096)
	if _, err := scanBackup(t, targz(t, archiveFile{"portainer.db", string(garbage)}), ScanInput{}); !errors.Is(err, ErrDatabaseCorrupt) {
		t.Fatalf("malformed db: %v", err)
	}
	archive := standardArchive(t, "", standardDB().build(t), "portainer.db")
	if _, err := scanBackup(t, archive[:len(archive)/2], ScanInput{}); !errors.Is(err, ErrArchiveCorrupt) {
		t.Fatalf("truncated: %v", err)
	}
	if _, err := scanBackup(t, targz(t, archiveFile{"compose/1/docker-compose.yml", "x"}), ScanInput{}); !errors.Is(err, ErrNoDatabase) {
		t.Fatalf("no db: %v", err)
	}
	old := standardDB()
	old.version = map[string]string{"DB_VERSION": "24"}
	if _, err := scanBackup(t, targz(t, archiveFile{"portainer.db", string(old.build(t))}), ScanInput{}); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("1.x store: %v", err)
	}
	legacy2 := standardDB()
	legacy2.version = map[string]string{"DB_VERSION": "35"}
	if _, err := scanBackup(t, targz(t, archiveFile{"portainer.db", string(legacy2.build(t))}), ScanInput{}); err != nil {
		t.Fatalf("a pre-2.19 store with DB_VERSION must read: %v", err)
	}
	three := standardDB()
	three.version = map[string]string{"VERSION": `{"SchemaVersion":"3.0.0"}`}
	if _, err := scanBackup(t, targz(t, archiveFile{"portainer.db", string(three.build(t))}), ScanInput{}); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("3.x store: %v", err)
	}
	bomb := targz(t, archiveFile{"filler.bin", strings.Repeat("\x00", 4<<20)})
	dir := t.TempDir()
	src := portainerBackupSource{tmpDir: dir, limits: tarLimits{MaxEntries: 100, MaxTotal: 1 << 20}}
	if _, err := src.readBackupArchive(context.Background(), bytes.NewReader(bomb), ""); !errors.Is(err, ErrArchiveTooLarge) {
		t.Fatalf("bomb: %v", err)
	}
}

// FuzzReadPortainerDB: no byte string makes the database reader panic or hang.
func FuzzReadPortainerDB(f *testing.F) {
	f.Add([]byte("not a database"))
	f.Add(bytes.Repeat([]byte{0}, 8192))
	outOfRange, selfRef := corruptFixtures(f)
	f.Add(outOfRange)
	f.Add(selfRef)
	f.Fuzz(func(t *testing.T, data []byte) {
		p := filepath.Join(t.TempDir(), "f.db")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := readPortainerDB(context.Background(), p, "")
		if err == nil {
			return
		}
		if !errors.Is(err, ErrDatabaseCorrupt) && !errors.Is(err, ErrUnsupportedVersion) && !errors.Is(err, ErrTooManyStacks) && !errors.Is(err, ErrArchiveTooManyEntries) {
			t.Fatalf("untyped error: %v", err)
		}
	})
}

// TestPickStackFileOrder: the flat compose/<id>/ file is current; a commit or version folder is
// only a fallback for a store that has no flat file, and a .bak copy is never a candidate.
func TestPickStackFileOrder(t *testing.T) {
	st := portainerStack{ID: 7, EntryPoint: "docker-compose.yml", StackFileVersion: 2,
		GitConfig: &portainerGit{ConfigFilePath: "docker-compose.yml", ConfigHash: "abc"}}
	files := map[string]string{
		"compose/7/docker-compose.yml":     "flat",
		"compose/7/abc/docker-compose.yml": "commit",
		"compose/7/v2/docker-compose.yml":  "v2",
	}
	if got, _ := pickStackFile(st, files); got != "flat" {
		t.Fatalf("flat file must win, got %q", got)
	}
	delete(files, "compose/7/docker-compose.yml")
	if got, _ := pickStackFile(st, files); got != "commit" {
		t.Fatalf("commit folder is the first fallback, got %q", got)
	}
	delete(files, "compose/7/abc/docker-compose.yml")
	if got, _ := pickStackFile(st, files); got != "v2" {
		t.Fatalf("version folder is the next fallback, got %q", got)
	}
	if _, ok := pickStackFile(st, map[string]string{"compose/7/docker-compose.yml.bak": "old"}); ok {
		t.Fatal("a .bak copy must never be picked")
	}
}
