// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

func newTestFiles(m *memDocker) *FileService {
	s := NewFileService(func(context.Context, string) (fileDocker, error) { return m, nil }, slog.New(slog.DiscardHandler))
	return s
}

// noHelperLeft is the "helper removed after each operation" floor.
func noHelperLeft(t *testing.T, m *memDocker, op string) {
	t.Helper()
	if n := m.liveHelpers(); n != 0 {
		t.Fatalf("%s left %d helper container(s) behind", op, n)
	}
	if len(m.created) == 0 {
		t.Fatalf("%s created no helper at all", op)
	}
}

func download(t *testing.T, s *FileService, rel string) (DownloadMeta, []byte, error) {
	t.Helper()
	var meta DownloadMeta
	var buf bytes.Buffer
	err := s.Download(context.Background(), "e1", "data", rel, func(m DownloadMeta) (io.Writer, error) {
		meta = m
		return &buf, nil
	})
	return meta, buf.Bytes(), err
}

// TestUploadMkdirEditRenameDeleteRoundTrip walks every write and checks the volume after each,
// and that no helper outlives its operation.
func TestUploadMkdirEditRenameDeleteRoundTrip(t *testing.T) {
	m := newMemDocker()
	s := newTestFiles(m)
	ctx := context.Background()

	err := s.Upload(ctx, "e1", "data", "", []UploadFile{
		{Name: "a.txt", Size: 5, Body: strings.NewReader("hello")},
		{Name: "b.bin", Size: 3, Body: bytes.NewReader([]byte{0, 1, 2})},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "upload")
	if n := m.file("a.txt"); n == nil || string(n.body) != "hello" {
		t.Fatalf("a.txt after upload = %+v", n)
	}

	if err := s.Mkdir(ctx, "e1", "data", "docs"); err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "mkdir")
	if n := m.file("docs"); n == nil || n.typ != tar.TypeDir {
		t.Fatalf("docs after mkdir = %+v", n)
	}

	if err := s.WriteText(ctx, "e1", "data", "a.txt", "hello, world"); err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "edit")
	if got, err := s.ReadText(ctx, "e1", "data", "a.txt"); err != nil || got.Content != "hello, world" {
		t.Fatalf("read back = %+v, %v", got, err)
	}

	if err := s.Rename(ctx, "e1", "data", "a.txt", "c.txt"); err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "rename")
	if m.file("a.txt") != nil || m.file("c.txt") == nil {
		t.Fatal("rename did not move a.txt to c.txt")
	}

	if err := s.Delete(ctx, "e1", "data", "docs"); err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "delete")
	if m.file("docs") != nil {
		t.Fatal("docs survived delete")
	}

	list, err := s.List(ctx, "e1", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	noHelperLeft(t, m, "list")
	var names []string
	for _, e := range list.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "b.bin,c.txt" {
		t.Fatalf("listing = %v", names)
	}
}

// TestReadsNeverStartAHelperAndMountReadOnly: listing, downloading and opening a file use a
// created, never-started helper with the volume mounted read-only.
func TestReadsNeverStartAHelperAndMountReadOnly(t *testing.T) {
	m := newMemDocker()
	m.put("dir", &memNode{typ: tar.TypeDir})
	m.put("dir/f.txt", &memNode{typ: tar.TypeReg, body: []byte("text")})
	s := newTestFiles(m)
	ctx := context.Background()
	if _, err := s.List(ctx, "e1", "data", "dir"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := download(t, s, "dir/f.txt"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := download(t, s, "dir"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadText(ctx, "e1", "data", "dir/f.txt"); err != nil {
		t.Fatal(err)
	}
	if len(m.started) != 0 {
		t.Fatalf("a read started a helper: %v", m.started)
	}
	for _, o := range m.created {
		if !o.HostConfig.Mounts[0].ReadOnly {
			t.Fatal("a read mounted the volume read-write")
		}
	}
	noHelperLeft(t, m, "reads")
}

// TestDownloadsStreamTheEntryAndStopAtTheCap: a file arrives byte for byte, a folder as a tar
// named after it, and a file past the cap is refused before a byte is sent.
func TestDownloadsStreamTheEntryAndStopAtTheCap(t *testing.T) {
	m := newMemDocker()
	m.put("f.txt", &memNode{typ: tar.TypeReg, body: []byte("0123456789")})
	m.put("d", &memNode{typ: tar.TypeDir})
	m.put("d/x", &memNode{typ: tar.TypeReg, body: []byte("xx")})
	s := newTestFiles(m)

	meta, body, err := download(t, s, "f.txt")
	if err != nil || string(body) != "0123456789" || meta.Name != "f.txt" || meta.Dir {
		t.Fatalf("file download: %+v %q %v", meta, body, err)
	}
	meta, body, err = download(t, s, "d")
	if err != nil || !meta.Dir || meta.Name != "d.tar" {
		t.Fatalf("folder download: %+v %v", meta, err)
	}
	tr := tar.NewReader(bytes.NewReader(body))
	var names []string
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != "d/,d/x" {
		t.Fatalf("folder tar = %v", names)
	}
	_, body, err = download(t, s, "")
	if err != nil || !bytes.Contains(body, []byte("data/f.txt")) {
		t.Fatalf("root download should be named after the volume: %v", err)
	}

	s.limits.download = 5
	started := false
	err = s.Download(context.Background(), "e1", "data", "f.txt", func(DownloadMeta) (io.Writer, error) {
		started = true
		return io.Discard, nil
	})
	if !errors.Is(err, ErrFileTooLarge) || started {
		t.Fatalf("oversize download: err %v, started %v; want ErrFileTooLarge before the stream", err, started)
	}
	noHelperLeft(t, m, "download")
}

// TestTextEditIsUTF8AndAtMostOneMiB: binary or oversize files open read-only nowhere, and a save
// that is too large or not UTF-8 writes nothing.
func TestTextEditIsUTF8AndAtMostOneMiB(t *testing.T) {
	m := newMemDocker()
	m.put("bin", &memNode{typ: tar.TypeReg, body: []byte{'a', 0, 'b'}})
	m.put("latin1", &memNode{typ: tar.TypeReg, body: []byte{0xe9, 't', 0xe9}})
	m.put("big", &memNode{typ: tar.TypeReg, body: bytes.Repeat([]byte("a"), int(maxEditBytes)+1)})
	m.put("max", &memNode{typ: tar.TypeReg, body: bytes.Repeat([]byte("a"), int(maxEditBytes))})
	m.put("dir", &memNode{typ: tar.TypeDir})
	s := newTestFiles(m)
	ctx := context.Background()

	for name, want := range map[string]error{"bin": ErrFileNotText, "latin1": ErrFileNotText, "big": ErrFileTooLarge, "dir": ErrIsADirectory} {
		if _, err := s.ReadText(ctx, "e1", "data", name); !errors.Is(err, want) {
			t.Errorf("ReadText(%s) = %v; want %v", name, err, want)
		}
	}
	if got, err := s.ReadText(ctx, "e1", "data", "max"); err != nil || int64(len(got.Content)) != maxEditBytes {
		t.Fatalf("a file of exactly 1 MiB: %v", err)
	}

	copies := len(m.copiedTo)
	if err := s.WriteText(ctx, "e1", "data", "max", strings.Repeat("b", int(maxEditBytes)+1)); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("oversize save = %v", err)
	}
	if err := s.WriteText(ctx, "e1", "data", "max", "a\x00b"); !errors.Is(err, ErrFileNotText) {
		t.Fatalf("NUL save = %v", err)
	}
	if err := s.WriteText(ctx, "e1", "data", "max", string([]byte{0xff, 0xfe})); !errors.Is(err, ErrFileNotText) {
		t.Fatalf("invalid UTF-8 save = %v", err)
	}
	if err := s.WriteText(ctx, "e1", "data", "bin", "now text"); !errors.Is(err, ErrFileNotText) {
		t.Fatalf("saving over a binary file = %v", err)
	}
	if len(m.copiedTo) != copies {
		t.Fatal("a refused save still wrote to the volume")
	}
}

// TestWritesKeepOwnerAndMode: an edit keeps the file's owner and mode, and a new file or folder
// takes the owner of the folder it lands in instead of root.
func TestWritesKeepOwnerAndMode(t *testing.T) {
	m := newMemDocker()
	m.put("app", &memNode{typ: tar.TypeDir, uid: 33, gid: 33})
	m.put("app/conf", &memNode{typ: tar.TypeReg, body: []byte("x=1"), uid: 1000, gid: 1001, mode: 0o600})
	s := newTestFiles(m)
	ctx := context.Background()
	if err := s.WriteText(ctx, "e1", "data", "app/conf", "x=2"); err != nil {
		t.Fatal(err)
	}
	if n := m.file("app/conf"); n.uid != 1000 || n.gid != 1001 || n.mode != 0o600 || string(n.body) != "x=2" {
		t.Fatalf("edited file = %+v", n)
	}
	if err := s.Upload(ctx, "e1", "data", "app", []UploadFile{{Name: "new", Size: 1, Body: strings.NewReader("y")}}, false); err != nil {
		t.Fatal(err)
	}
	if n := m.file("app/new"); n.uid != 33 || n.gid != 33 {
		t.Fatalf("uploaded file = %+v", n)
	}
	if err := s.Mkdir(ctx, "e1", "data", "app/sub"); err != nil {
		t.Fatal(err)
	}
	if n := m.file("app/sub"); n.uid != 33 || n.typ != tar.TypeDir {
		t.Fatalf("new folder = %+v", n)
	}
}

// TestOverwriteKeepsTheReplacedFilesOwnerAndMode: an upload that replaces a file keeps that
// file's owner and mode; a new file in the same upload takes the folder's owner and 0644.
func TestOverwriteKeepsTheReplacedFilesOwnerAndMode(t *testing.T) {
	m := newMemDocker()
	m.put("app", &memNode{typ: tar.TypeDir, uid: 33, gid: 33})
	m.put("app/conf", &memNode{typ: tar.TypeReg, body: []byte("old"), uid: 1000, gid: 1001, mode: 0o600})
	s := newTestFiles(m)
	err := s.Upload(context.Background(), "e1", "data", "app", []UploadFile{
		{Name: "conf", Size: 3, Body: strings.NewReader("new")},
		{Name: "fresh", Size: 1, Body: strings.NewReader("x")},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if n := m.file("app/conf"); n.uid != 1000 || n.gid != 1001 || n.mode != 0o600 || string(n.body) != "new" {
		t.Fatalf("replaced file = %+v", n)
	}
	if n := m.file("app/fresh"); n.uid != 33 || n.gid != 33 || n.mode != 0o644 {
		t.Fatalf("new file = %+v", n)
	}
}

// TestFirstHeaderReadsABoundedPrefix: learning a folder's owner reads its own header and stops;
// an archive whose first header needs more than ownerReadBytes is refused, not read on.
func TestFirstHeaderReadsABoundedPrefix(t *testing.T) {
	m := newMemDocker()
	m.put("big", &memNode{typ: tar.TypeDir, uid: 7, gid: 7})
	m.put("big/blob", &memNode{typ: tar.TypeReg, body: bytes.Repeat([]byte("z"), 1<<20)})
	s := newTestFiles(m)
	if err := s.Upload(context.Background(), "e1", "data", "big", []UploadFile{{Name: "n", Size: 1, Body: strings.NewReader("n")}}, false); err != nil {
		t.Fatal(err)
	}
	if m.archiveRead > ownerReadBytes {
		t.Fatalf("an upload read %d bytes of the folder archive; the owner needs at most %d", m.archiveRead, ownerReadBytes)
	}

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	h := &tar.Header{Name: "v/", Typeflag: tar.TypeDir, Mode: 0o755, Format: tar.FormatPAX,
		PAXRecords: map[string]string{"comment": strings.Repeat("p", 2*ownerReadBytes)}}
	if err := tw.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if _, err := tar.NewReader(bytes.NewReader(raw)).Next(); err != nil {
		t.Fatalf("the oversized header is itself readable without a budget: %v", err)
	}
	sess := &session{d: &paddedArchive{memDocker: m, raw: raw}}
	if _, _, err := sess.firstHeader(context.Background(), "x", ""); err == nil {
		t.Fatal("firstHeader read past ownerReadBytes")
	}
}

// paddedArchive answers every archive request with raw.
type paddedArchive struct {
	*memDocker
	raw []byte
}

func (p *paddedArchive) CopyFromContainer(context.Context, string, client.CopyFromContainerOptions) (client.CopyFromContainerResult, error) {
	return client.CopyFromContainerResult{Content: io.NopCloser(bytes.NewReader(p.raw)), Stat: container.PathStat{Mode: fs.ModeDir | 0o755}}, nil
}

// TestRootDownloadOverAKnownSizeIsRefusedFirst: when the daemon reports the volume's size and it
// is past the cap, the download is refused before a header is sent.
func TestRootDownloadOverAKnownSizeIsRefusedFirst(t *testing.T) {
	m := newMemDocker()
	m.volumes["data"] = volume.Volume{Name: "data", Driver: "local", UsageData: &volume.UsageData{Size: 100, RefCount: 0}}
	s := newTestFiles(m)
	s.limits.download = 50
	started := false
	err := s.Download(context.Background(), "e1", "data", "", func(DownloadMeta) (io.Writer, error) {
		started = true
		return io.Discard, nil
	})
	if !errors.Is(err, ErrFileTooLarge) || started {
		t.Fatalf("err %v, started %v; want ErrFileTooLarge before the stream", err, started)
	}
}

// TestRenameThatMovedNothingIsAConflict: a target that appears between the checks and the move
// makes mv -n do nothing and exit 0; the rename must report a conflict, not success.
func TestRenameThatMovedNothingIsAConflict(t *testing.T) {
	m := newMemDocker()
	m.put("a", &memNode{typ: tar.TypeReg, body: []byte("a")})
	m.beforeMove = func(m *memDocker) {
		m.files["b"] = &memNode{typ: tar.TypeReg, body: []byte("someone else's"), mode: 0o644}
	}
	s := newTestFiles(m)
	if err := s.Rename(context.Background(), "e1", "data", "a", "b"); !errors.Is(err, ErrFileExists) {
		t.Fatalf("rename onto a target that appeared = %v; want ErrFileExists", err)
	}
	if m.file("a") == nil || string(m.file("b").body) != "someone else's" {
		t.Fatal("the race changed the files")
	}
	noHelperLeft(t, m, "rename")
}

// TestModeZeroIsKeptWhenReplaced: a file with mode 0000 stays 0000 after an edit or an upload
// that replaces it; 0 is a real mode, not "unset".
func TestModeZeroIsKeptWhenReplaced(t *testing.T) {
	m := newMemDocker()
	m.put("locked", &memNode{typ: tar.TypeReg, body: []byte("x"), uid: 5, gid: 5})
	m.put("sealed", &memNode{typ: tar.TypeReg, body: []byte("x"), uid: 5, gid: 5})
	m.files["locked"].mode = 0
	m.files["sealed"].mode = 0
	s := newTestFiles(m)
	ctx := context.Background()
	if err := s.WriteText(ctx, "e1", "data", "locked", "y"); err != nil {
		t.Fatal(err)
	}
	if err := s.Upload(ctx, "e1", "data", "", []UploadFile{{Name: "sealed", Size: 1, Body: strings.NewReader("y")}}, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"locked", "sealed"} {
		if n := m.file(name); n.mode != 0 || n.uid != 5 || string(n.body) != "y" {
			t.Errorf("%s after replace = mode %o uid %d body %q; want mode 0, uid 5", name, n.mode, n.uid, n.body)
		}
	}
}

// TestConflictsAndRootAreRefused: an upload over an existing name needs overwrite, a rename onto
// an existing name and any rename or delete of the root are refused, and nothing changes.
func TestConflictsAndRootAreRefused(t *testing.T) {
	m := newMemDocker()
	m.put("a", &memNode{typ: tar.TypeReg, body: []byte("old")})
	m.put("b", &memNode{typ: tar.TypeReg, body: []byte("b")})
	m.put("d", &memNode{typ: tar.TypeDir})
	s := newTestFiles(m)
	ctx := context.Background()
	up := func(name string, overwrite bool) error {
		return s.Upload(ctx, "e1", "data", "", []UploadFile{{Name: name, Size: 3, Body: strings.NewReader("new")}}, overwrite)
	}
	if err := up("a", false); !errors.Is(err, ErrFileExists) {
		t.Fatalf("upload over a file without overwrite = %v", err)
	}
	if err := up("d", true); !errors.Is(err, ErrFileExists) {
		t.Fatalf("upload over a folder = %v", err)
	}
	if err := up("a", true); err != nil || string(m.file("a").body) != "new" {
		t.Fatalf("upload with overwrite = %v", err)
	}
	if err := s.Rename(ctx, "e1", "data", "a", "b"); !errors.Is(err, ErrFileExists) {
		t.Fatalf("rename onto b = %v", err)
	}
	if err := s.Rename(ctx, "e1", "data", "a", "../x"); !errors.Is(err, ErrFileNameInvalid) {
		t.Fatalf("rename with a path = %v", err)
	}
	if err := s.Mkdir(ctx, "e1", "data", "d"); !errors.Is(err, ErrFileExists) {
		t.Fatalf("mkdir over d = %v", err)
	}
	for _, root := range []string{"", "."} {
		if err := s.Delete(ctx, "e1", "data", root); !errors.Is(err, ErrRootRefused) {
			t.Fatalf("delete root %q = %v", root, err)
		}
		if err := s.Rename(ctx, "e1", "data", root, "x"); !errors.Is(err, ErrRootRefused) {
			t.Fatalf("rename root %q = %v", root, err)
		}
	}
	if err := s.Delete(ctx, "e1", "data", "ghost"); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("delete missing = %v", err)
	}
	if len(m.started) != 0 {
		t.Fatalf("a refused write started a helper: %v", m.started)
	}
	if err := s.Upload(ctx, "e1", "data", "", []UploadFile{{Name: "x", Size: 1, Body: strings.NewReader("1")}, {Name: "x", Size: 1, Body: strings.NewReader("2")}}, true); !errors.Is(err, ErrFileNameInvalid) {
		t.Fatalf("upload naming one file twice = %v", err)
	}
}

// TestSymlinksAreListedButNeverFollowed: a link shows in its folder with its target, and every
// operation that would pass through it or read it is refused.
func TestSymlinksAreListedButNeverFollowed(t *testing.T) {
	m := newMemDocker()
	m.put("link", &memNode{typ: tar.TypeSymlink, link: "/"})
	m.put("d", &memNode{typ: tar.TypeDir})
	s := newTestFiles(m)
	ctx := context.Background()
	list, err := s.List(ctx, "e1", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range list.Entries {
		found = found || (e.Name == "link" && e.Type == FileTypeSymlink && e.LinkTarget == "/")
	}
	if !found {
		t.Fatalf("the link is not listed: %+v", list.Entries)
	}
	checks := map[string]error{}
	_, checks["list link"] = s.List(ctx, "e1", "data", "link")
	_, checks["list through link"] = s.List(ctx, "e1", "data", "link/etc")
	_, _, checks["download link"] = download(t, s, "link")
	_, _, checks["download through link"] = download(t, s, "link/etc/shadow")
	_, checks["read link"] = s.ReadText(ctx, "e1", "data", "link")
	checks["write through link"] = s.WriteText(ctx, "e1", "data", "link/x", "y")
	checks["upload through link"] = s.Upload(ctx, "e1", "data", "link", []UploadFile{{Name: "x", Size: 1, Body: strings.NewReader("y")}}, false)
	checks["mkdir through link"] = s.Mkdir(ctx, "e1", "data", "link/x")
	checks["delete through link"] = s.Delete(ctx, "e1", "data", "link/etc")
	for what, err := range checks {
		if !errors.Is(err, ErrFileSymlink) {
			t.Errorf("%s = %v; want ErrFileSymlink", what, err)
		}
	}
	if err := s.Delete(ctx, "e1", "data", "link"); err != nil || m.file("link") != nil {
		t.Fatalf("deleting the link itself = %v", err)
	}
}

// TestRefusedVolumesNeverGetAHelper: a missing volume is not created, McHarbor's own volumes,
// secret volumes and bind-backed volumes are refused, and an offline host says so.
func TestRefusedVolumesNeverGetAHelper(t *testing.T) {
	cases := map[string]struct {
		setup func(m *memDocker)
		want  func(error) bool
	}{
		"missing": {func(m *memDocker) { delete(m.volumes, "data") }, cerrdefs.IsNotFound},
		"labelled protected": {func(m *memDocker) {
			m.volumes["data"] = volume.Volume{Name: "data", Labels: map[string]string{coredocker.ProtectedLabel: "true"}}
		}, func(err error) bool { return errors.Is(err, coredocker.ErrProtectedResource) }},
		"secret volume": {func(m *memDocker) {
			m.volumes["data"] = volume.Volume{Name: "data", Labels: map[string]string{coredocker.SecretVolumeLabel: "true"}}
		}, func(err error) bool { return errors.Is(err, coredocker.ErrProtectedResource) }},
		"mounted by McHarbor": {func(m *memDocker) {
			m.listed = []container.Summary{{ID: "app", Names: []string{"/mcharbor"}, Image: "ghcr.io/therealmcsparrow/mcharbor:latest", State: "running", Mounts: []container.MountPoint{{Type: "volume", Name: "data"}}}}
		}, func(err error) bool { return errors.Is(err, coredocker.ErrProtectedResource) }},
		"bind backed": {func(m *memDocker) {
			m.volumes["data"] = volume.Volume{Name: "data", Driver: "local", Options: map[string]string{"type": "none", "o": "bind", "device": "/"}}
		}, func(err error) bool { return errors.Is(err, ErrBindBackedVolume) }},
		"offline": {func(m *memDocker) {
			m.imageMissing = true
			m.pullErr = errors.New("no such host")
		}, func(err error) bool { return errors.Is(err, helperctr.ErrImageUnavailable) }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMemDocker()
			c.setup(m)
			s := newTestFiles(m)
			if _, err := s.List(context.Background(), "e1", "data", ""); !c.want(err) {
				t.Fatalf("List = %v", err)
			}
			if len(m.created) != 0 {
				t.Fatal("a refused volume still got a helper")
			}
		})
	}
}

// TestListingNamesRunningContainersAndSweepsLeftovers: the listing names the running containers
// that write warnings must show, and the first operation on an environment sweeps stale helpers
// once, not on every call.
func TestListingNamesRunningContainersAndSweepsLeftovers(t *testing.T) {
	m := newMemDocker()
	now := time.Unix(1_800_000_000, 0)
	m.listed = []container.Summary{
		{ID: "web", Names: []string{"/web"}, State: "running", Mounts: []container.MountPoint{{Type: "volume", Name: "data"}}},
		{ID: "job", Names: []string{"/job"}, State: "exited", Mounts: []container.MountPoint{{Type: "volume", Name: "data"}}},
		{ID: "stale", Names: []string{"/stale"}, State: "created", Created: now.Add(-3 * time.Hour).Unix(), Labels: map[string]string{helperctr.Label: helperPurpose}, Mounts: []container.MountPoint{{Type: "volume", Name: "data"}}},
	}
	s := newTestFiles(m)
	s.now = func() time.Time { return now }
	list, err := s.List(context.Background(), "e1", "data", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(list.RunningContainers, ",") != "web" {
		t.Fatalf("running = %v", list.RunningContainers)
	}
	if m.removed != 2 {
		t.Fatalf("removed %d containers; want the stale helper plus the listing's own", m.removed)
	}
	calls := m.listCalls
	if _, err := s.List(context.Background(), "e1", "data", ""); err != nil {
		t.Fatal(err)
	}
	if m.listCalls != calls+1 {
		t.Fatalf("the janitor swept again within its interval: %d list calls", m.listCalls-calls)
	}
}
