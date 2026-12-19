// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// portainerBackupSource reads an uploaded Portainer backup without extracting it: the archive is
// streamed once, the database goes to a private temp file, and the compose files stay in memory.
type portainerBackupSource struct {
	tmpDir string
	// limits overrides the archive caps in tests; the zero value means the design's caps.
	limits tarLimits
}

// backupContents is what the archive walk kept.
type backupContents struct {
	dbPath    string
	encrypted bool
	files     map[string]string
}

// backupEntry maps an archive name to the name the import knows it by, accepting a leading "/"
// (already cleaned away) and one wrapper directory that older backups put everything in.
func backupEntry(name string) (string, bool) {
	if known(name) {
		return name, true
	}
	if _, rest, ok := strings.Cut(name, "/"); ok && known(rest) {
		return rest, true
	}
	return "", false
}

// known reports whether a name is on the backup allow-list: the database, or a compose or env
// file under compose/<id>/ no deeper than six levels, never a .bak copy.
func known(name string) bool {
	if name == "portainer.db" || name == "portainer.edb" {
		return true
	}
	if !strings.HasPrefix(name, "compose/") || strings.HasSuffix(name, ".bak") || strings.Count(name, "/") > 6 {
		return false
	}
	parts := strings.Split(name, "/")
	if len(parts) < 3 {
		return false
	}
	if _, err := strconv.Atoi(parts[1]); err != nil {
		return false
	}
	base := path.Base(name)
	return base == ".env" || strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".env")
}

// readBackupArchive decrypts and walks the backup, keeping only allow-listed entries under the
// design's caps: 1 GiB uncompressed, 50k entries, 1 MiB per compose or env file, 512 MiB database.
func (s portainerBackupSource) readBackupArchive(ctx context.Context, r io.Reader, password string) (*backupContents, error) {
	plain, format, err := decryptBackup(r, password)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(plain)
	if err != nil {
		if format == formatLegacy {
			return nil, ErrWrongPassword
		}
		if errors.Is(err, ErrWrongPassword) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: not a gzip archive", ErrArchiveCorrupt)
	}
	defer func() { closeutil.Report(gz.Close(), "backup gzip stream") }()
	out := &backupContents{files: map[string]string{}}
	var plainDB, encDB bool
	budget := int64(maxSourceBytes)
	rule := func(name string) (int64, bool) {
		canon, ok := backupEntry(name)
		if !ok {
			return 0, false
		}
		if canon == "portainer.db" || canon == "portainer.edb" {
			return maxDatabaseBytes, true
		}
		return maxStackFileBytes, true
	}
	lim := s.limits
	if lim.MaxEntries == 0 {
		lim = defaultBackupLimits()
	}
	err = walkTar(ctx, gz, lim, rule, func(name string, body io.Reader, size int64) error {
		canon, _ := backupEntry(name)
		switch canon {
		case "portainer.db", "portainer.edb":
			if canon == "portainer.db" {
				plainDB = true
			} else {
				encDB = true
			}
			if plainDB && encDB {
				return ErrInconsistentStore
			}
			p, err := s.writeTemp(body, size)
			if err != nil {
				return err
			}
			if out.dbPath != "" {
				s.remove(out.dbPath)
			}
			out.dbPath, out.encrypted = p, canon == "portainer.edb"
			return nil
		}
		b, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		budget -= int64(len(b))
		if budget < 0 {
			return ErrSourceTooLarge
		}
		out.files[canon] = string(b)
		return nil
	})
	if err != nil {
		if out.dbPath != "" {
			s.remove(out.dbPath)
		}
		if errors.Is(err, ErrArchiveCorrupt) && format == formatLegacy {
			return nil, ErrWrongPassword
		}
		return nil, err
	}
	if out.dbPath == "" {
		return nil, ErrNoDatabase
	}
	return out, nil
}

// writeTemp streams the database to a private file; nothing else in the archive touches disk.
func (s portainerBackupSource) writeTemp(body io.Reader, size int64) (string, error) {
	if err := os.MkdirAll(s.tmpDir, 0o700); err != nil {
		return "", fmt.Errorf("creating the import temp folder: %w", err)
	}
	p := filepath.Join(s.tmpDir, xid.New().String()+".db")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("creating the database temp file: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(body, size))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n != size {
		err = ErrArchiveCorrupt
	}
	if err != nil {
		s.remove(p)
		return "", err
	}
	return p, nil
}

// remove deletes a temp file and logs nothing about its content.
func (s portainerBackupSource) remove(p string) {
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		closeutil.Report(err, "removing an import temp file")
	}
}

// Scan reads the uploaded backup at in.BackupPath. The password and the secret key are used
// once; the database temp file is removed before Scan returns.
func (s portainerBackupSource) Scan(ctx context.Context, in ScanInput) (*Staged, error) {
	f, err := os.Open(in.BackupPath)
	if err != nil {
		return nil, fmt.Errorf("opening the uploaded backup: %w", err)
	}
	defer func() { closeutil.Report(f.Close(), "uploaded backup") }()
	contents, err := s.readBackupArchive(ctx, f, in.Password)
	if err != nil {
		return nil, err
	}
	defer s.remove(contents.dbPath)
	if contents.encrypted && in.SecretKey == "" {
		return nil, ErrEncryptedStore
	}
	secret := ""
	if contents.encrypted {
		secret = in.SecretKey
	}
	data, err := readPortainerDB(ctx, contents.dbPath, secret)
	if err != nil {
		return nil, err
	}
	files, fileErr := map[int]string{}, map[int]string{}
	for _, st := range data.Stacks {
		if text, ok := pickStackFile(st, contents.files); ok {
			files[st.ID] = text
		} else {
			fileErr[st.ID] = "file_missing"
		}
	}
	label := in.BackupName
	if label == "" {
		label = "backup"
	}
	out := &Staged{Kind: SourcePortainerBackup, Label: label, Version: data.Version, Endpoints: endpointNames(data.Endpoints),
		Items: stagePortainer(data.Stacks, files, fileErr, data.Registries, data.Endpoints, true)}
	return out, nil
}

// pickStackFile finds a stack's current compose file under compose/<id>/: a Git stack's commit
// folder first, then the v<N> folder of its file version, then the folder itself, then the
// highest v<N> there is. Which folder Portainer treats as current was not confirmed from its
// source, so this order is the import's own and the review shows what it picked.
func pickStackFile(st portainerStack, files map[string]string) (string, bool) {
	entry := st.EntryPoint
	if entry == "" {
		entry = "docker-compose.yml"
	}
	if st.GitConfig != nil && st.GitConfig.ConfigFilePath != "" {
		entry = strings.TrimPrefix(path.Clean("/"+st.GitConfig.ConfigFilePath), "/")
	}
	base := "compose/" + strconv.Itoa(st.ID)
	var dirs []string
	if st.GitConfig != nil && st.GitConfig.ConfigHash != "" {
		dirs = append(dirs, base+"/"+st.GitConfig.ConfigHash)
	}
	if st.StackFileVersion > 0 {
		dirs = append(dirs, base+"/v"+strconv.Itoa(st.StackFileVersion))
	}
	dirs = append(dirs, base)
	var versions []int
	for name := range files {
		rest, ok := strings.CutPrefix(name, base+"/v")
		if !ok {
			continue
		}
		num, _, _ := strings.Cut(rest, "/")
		if n, err := strconv.Atoi(num); err == nil {
			versions = append(versions, n)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(versions)))
	for _, n := range versions {
		dirs = append(dirs, base+"/v"+strconv.Itoa(n))
	}
	for _, d := range dirs {
		if text, ok := files[d+"/"+entry]; ok {
			return text, true
		}
	}
	return "", false
}
