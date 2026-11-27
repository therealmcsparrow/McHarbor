// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// plantSymlink creates link -> target, skipping the test on a host that refuses symlinks.
func plantSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are unavailable here: %v", err)
	}
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFileEqual(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s holds %q, want %q", path, got, want)
	}
}

// TestFetchedArchiveTrustGate: only the run's own mcharbor.tar inside its own mcharbor-fetch-<run> folder,
// directly in the current temp root, passes validatedArchivePath and cleanBackupArchiveSource.
func TestFetchedArchiveTrustGate(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	root := f.useTempRoot(t)
	otherRoot := t.TempDir()
	elsewhere := t.TempDir()
	body := []byte("archive")

	own := filepath.Join(root, fetchedArchivePrefix+f.runID, "mcharbor.tar")
	// A fetch folder is trusted only in the private shape fetchFromDestination makes it.
	if err := os.Mkdir(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, own, body)

	cases := map[string]func(t *testing.T) string{
		"folder without the prefix": func(t *testing.T) string {
			p := filepath.Join(root, "other", "mcharbor.tar")
			writeFile(t, p, body)
			return p
		},
		"nested fetch folder": func(t *testing.T) string {
			p := filepath.Join(root, "sub", fetchedArchivePrefix+f.runID, "mcharbor.tar")
			writeFile(t, p, body)
			return p
		},
		"another run's fetch folder": func(t *testing.T) string {
			p := filepath.Join(root, fetchedArchivePrefix+"run2", "mcharbor.tar")
			writeFile(t, p, body)
			return p
		},
		"fetch folder under another root": func(t *testing.T) string {
			p := filepath.Join(otherRoot, fetchedArchivePrefix+f.runID, "mcharbor.tar")
			writeFile(t, p, body)
			return p
		},
		"wrong file name": func(t *testing.T) string {
			p := filepath.Join(root, fetchedArchivePrefix+f.runID, "other.tar")
			writeFile(t, p, body)
			return p
		},
		"parent traversal": func(t *testing.T) string {
			p := filepath.Join(root, fetchedArchivePrefix+f.runID, "..", "..", filepath.Base(otherRoot), fetchedArchivePrefix+f.runID, "mcharbor.tar")
			writeFile(t, filepath.Join(otherRoot, fetchedArchivePrefix+f.runID, "mcharbor.tar"), body)
			return p
		},
		"symlinked fetch folder": func(t *testing.T) string {
			writeFile(t, filepath.Join(elsewhere, "mcharbor.tar"), body)
			link := filepath.Join(root, fetchedArchivePrefix+"linked")
			plantSymlink(t, elsewhere, link)
			return filepath.Join(link, "mcharbor.tar")
		},
		"symlinked archive file": func(t *testing.T) string {
			victim := filepath.Join(elsewhere, "victim")
			writeFile(t, victim, body)
			dir := filepath.Join(root, fetchedArchivePrefix+"filelink")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			plantSymlink(t, victim, filepath.Join(dir, "mcharbor.tar"))
			return filepath.Join(dir, "mcharbor.tar")
		},
	}
	if _, err := f.svc.validatedArchivePath(context.Background(), f.runID, own); err != nil {
		t.Fatalf("the run's own fetched copy was refused: %v", err)
	}
	if _, err := f.svc.cleanBackupArchiveSource(context.Background(), f.runID, own); err != nil {
		t.Fatalf("the run's own fetched copy was refused by the source check: %v", err)
	}
	for name, plant := range cases {
		t.Run(name, func(t *testing.T) {
			path := plant(t)
			if got, err := f.svc.validatedArchivePath(context.Background(), f.runID, path); err == nil {
				t.Errorf("validatedArchivePath accepted %s as %s", path, got)
			}
			if got, err := f.svc.cleanBackupArchiveSource(context.Background(), f.runID, path); err == nil {
				t.Errorf("cleanBackupArchiveSource accepted %s as %s", path, got)
			}
		})
	}
}

// TestFetchNeverFollowsAPlantedLink: a symlink planted at the fetch folder or at the partial name in a
// shared temp root is replaced, never written through, and the victim keeps its content.
func TestFetchNeverFollowsAPlantedLink(t *testing.T) {
	victimBytes := []byte("do-not-touch")
	cases := map[string]func(t *testing.T, folder, victimDir, victim string){
		"symlinked fetch folder": func(t *testing.T, folder, victimDir, _ string) {
			plantSymlink(t, victimDir, folder)
		},
		"symlinked partial name": func(t *testing.T, folder, _, victim string) {
			if err := os.MkdirAll(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			plantSymlink(t, victim, filepath.Join(folder, fetchedPartName))
		},
		"symlinked archive name with the right size": func(t *testing.T, folder, _, victim string) {
			if err := os.MkdirAll(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			plantSymlink(t, victim, filepath.Join(folder, fetchedArchiveName))
		},
	}
	for name, plant := range cases {
		t.Run(name, func(t *testing.T) {
			f := newLocalCopyFixture(t, false, "success")
			f.finish(t)
			root := f.useTempRoot(t)
			victimDir := t.TempDir()
			victim := filepath.Join(victimDir, "victim.db")
			writeFile(t, victim, victimBytes)
			sized := filepath.Join(victimDir, "sized")
			writeFile(t, sized, f.content)
			if name == "symlinked archive name with the right size" {
				victim = sized
			}
			plant(t, filepath.Join(root, fetchedArchivePrefix+f.runID), victimDir, victim)

			release, err := f.svc.ensureLocalArchive(context.Background(), f.runID, f.archive)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			readFileEqual(t, f.svc.fetchedArchivePath(context.Background(), f.runID), f.content)
			info, err := os.Lstat(f.svc.fetchedArchivePath(context.Background(), f.runID))
			if err != nil || !info.Mode().IsRegular() {
				t.Fatalf("the fetched archive is not a regular file: %v, %v", info, err)
			}
			dirInfo, err := os.Lstat(filepath.Join(root, fetchedArchivePrefix+f.runID))
			if err != nil || !dirInfo.IsDir() {
				t.Fatalf("the fetch folder is not a real directory: %v, %v", dirInfo, err)
			}
			if name == "symlinked archive name with the right size" {
				readFileEqual(t, victim, f.content)
			} else {
				readFileEqual(t, victim, victimBytes)
			}
			entries, err := os.ReadDir(victimDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 {
				t.Fatalf("the fetch wrote into the planted target: %d entries", len(entries))
			}
		})
	}
}

// archiveOpeners are every reader of a fetched copy; each returns what it served (nil when it served nothing).
func archiveOpeners(ctx context.Context) map[string]func(t *testing.T, f localCopyFixture) (*os.File, error) {
	return map[string]func(t *testing.T, f localCopyFixture) (*os.File, error){
		"openValidatedArchive": func(_ *testing.T, f localCopyFixture) (*os.File, error) {
			return f.svc.openValidatedArchive(ctx, f.runID, f.svc.fetchedArchivePath(ctx, f.runID))
		},
		"Download": func(_ *testing.T, f localCopyFixture) (*os.File, error) {
			d, err := f.svc.Download(ctx, f.runID)
			if d != nil {
				return d.File, err
			}
			return nil, err
		},
		"migration": func(t *testing.T, f localCopyFixture) (*os.File, error) {
			target := filepath.Join(t.TempDir(), "migrated", "mcharbor.tar")
			run := backupMigrationRun{ID: f.runID, ArchivePath: f.archive, ArchiveSize: int64(len(f.content))}
			err := f.svc.migrateRunArchive(ctx, run, target)
			if file, openErr := os.Open(target); openErr == nil {
				return file, err
			}
			return nil, err
		},
	}
}

// archiveSwaps replace the fetch folder or the archive between validation and open (CWE-367): with a link
// out of the temp root, or with a relative link to a run workspace inside it that os.Root alone follows.
var archiveSwaps = map[string]func(t *testing.T, root, folder, victimDir string){
	"folder linked out of the temp root": func(t *testing.T, _, folder, victimDir string) {
		mustRename(t, folder, folder+".moved")
		plantSymlink(t, victimDir, folder)
	},
	"folder linked to a workspace inside the temp root": func(t *testing.T, root, folder, _ string) {
		writeFile(t, filepath.Join(root, "mcharbor-run-other", fetchedArchiveName), []byte("secret"))
		mustRename(t, folder, folder+".moved")
		plantSymlink(t, "mcharbor-run-other", folder)
	},
	"archive linked to a file inside the temp root": func(t *testing.T, root, folder, _ string) {
		writeFile(t, filepath.Join(root, "mcharbor-run-other", fetchedArchiveName), []byte("secret"))
		archive := filepath.Join(folder, fetchedArchiveName)
		mustRename(t, archive, archive+".moved")
		plantSymlink(t, filepath.Join("..", "mcharbor-run-other", fetchedArchiveName), archive)
	},
}

func readAndClose(t *testing.T, file *os.File) []byte {
	t.Helper()
	defer closeLogged(file, "test archive")
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustRename(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// TestOpenRefusesAPathSwappedAfterValidation: every reader that opens the fetched copy, the migration
// included, is refused when the path is swapped between validation and open, and serves nothing.
func TestOpenRefusesAPathSwappedAfterValidation(t *testing.T) {
	ctx := context.Background()
	for openerName, open := range archiveOpeners(ctx) {
		for swapName, swap := range archiveSwaps {
			t.Run(openerName+"/"+swapName, func(t *testing.T) {
				f := newLocalCopyFixture(t, false, "success") //nolint:contextcheck // the fixture seeds its own test database
				f.finish(t)                                   //nolint:contextcheck // the fixture seeds its own test database
				root := f.useTempRoot(t)
				release, err := f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
				if err != nil {
					t.Fatal(err)
				}
				defer release()

				victimDir := t.TempDir()
				writeFile(t, filepath.Join(victimDir, fetchedArchiveName), []byte("secret"))
				folder := filepath.Join(root, fetchedArchivePrefix+f.runID)
				swapped := false
				afterArchiveValidated = func() {
					afterArchiveValidated = nil
					swap(t, root, folder, victimDir)
					swapped = true
				}
				t.Cleanup(func() { afterArchiveValidated = nil })

				file, err := open(t, f)
				if !swapped {
					t.Fatalf("the swap seam never ran (err %v)", err)
				}
				if file != nil {
					data := readAndClose(t, file)
					t.Fatalf("a swapped path was opened and served %q (err %v)", data, err)
				}
				if err == nil {
					t.Fatal("the swapped path was not refused")
				}
			})
		}
	}
}

// TestUnswappedArchivesStillOpen: the checks refuse only a swap; the fetched copy, a stored archive and a
// migration from the fetched copy all still serve the run's own bytes.
func TestUnswappedArchivesStillOpen(t *testing.T) {
	ctx := context.Background()
	t.Run("stored archive", func(t *testing.T) {
		f := newLocalCopyFixture(t, true, "success") //nolint:contextcheck // the fixture seeds its own test database
		file, err := f.svc.openValidatedArchive(ctx, f.runID, f.archive)
		if err != nil {
			t.Fatal(err)
		}
		if data := readAndClose(t, file); !bytes.Equal(data, f.content) {
			t.Fatalf("served %q, want %q", data, f.content)
		}
	})
	for name, open := range archiveOpeners(ctx) {
		t.Run("fetched copy/"+name, func(t *testing.T) {
			f := newLocalCopyFixture(t, false, "success") //nolint:contextcheck // the fixture seeds its own test database
			f.finish(t)                                   //nolint:contextcheck // the fixture seeds its own test database
			f.useTempRoot(t)
			release, err := f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			file, err := open(t, f)
			if err != nil {
				t.Fatal(err)
			}
			if file == nil {
				t.Fatal("nothing was served")
			}
			if data := readAndClose(t, file); !bytes.Equal(data, f.content) {
				t.Fatalf("served %q, want %q", data, f.content)
			}
		})
	}
}

// TestFetchedCopyReuseNeedsTheRecordedSize: a copy already in the temp root with the wrong size is
// fetched again instead of served.
func TestFetchedCopyReuseNeedsTheRecordedSize(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	f.finish(t)
	f.useTempRoot(t)
	target := f.svc.fetchedArchivePath(context.Background(), f.runID)
	writeFile(t, target, []byte("planted"))
	release, err := f.svc.ensureLocalArchive(context.Background(), f.runID, f.archive)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	readFileEqual(t, target, f.content)
}

// TestFetchedCopyIsHeldWhileInUse: the hourly temp sweep, the fetched-copy sweep and the manual cleanup
// leave a copy a reader holds, even when it looks an hour old, and remove it once the reader is done.
func TestFetchedCopyIsHeldWhileInUse(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	f.finish(t)
	root := f.useTempRoot(t)
	ctx := context.Background()
	release, err := f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
	if err != nil {
		t.Fatal(err)
	}
	fetched := f.svc.fetchedArchivePath(ctx, f.runID)
	folder := filepath.Dir(fetched)
	old := time.Now().Add(-3 * localCopyRefetchGrace)
	for _, p := range []string{fetched, folder} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := sweepTempRoot(ctx, root, time.Now(), time.Hour); err != nil {
		t.Fatal(err)
	}
	f.svc.sweepRefetchedCopies(ctx)
	getenv := func(k string) string {
		if k == tempDirEnv {
			return root
		}
		return ""
	}
	if _, err := cleanupTemp(ctx, f.database, f.svc.dataDir, getenv, time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fetched); err != nil {
		t.Fatalf("a copy in use was swept: %v", err)
	}

	release()
	if _, err := sweepTempRoot(ctx, root, time.Now(), time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("a released stale copy survived the temp sweep (%v)", err)
	}
}

// TestFetchedCopyReuseRefreshesTheFolderAge: the temp sweep ages the folder, so a reuse must move its
// mtime or a copy browsed for over an hour is deleted under the reader.
func TestFetchedCopyReuseRefreshesTheFolderAge(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	f.finish(t)
	f.useTempRoot(t)
	ctx := context.Background()
	release, err := f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
	if err != nil {
		t.Fatal(err)
	}
	release()
	fetched := f.svc.fetchedArchivePath(ctx, f.runID)
	folder := filepath.Dir(fetched)
	old := time.Now().Add(-3 * localCopyRefetchGrace)
	for _, p := range []string{fetched, folder} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	release, err = f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	info, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("a reused copy's folder kept its old mtime %s", info.ModTime())
	}
}
