// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// linuxDataRootFS reads the host through hostRoot ("/" for the agent, "/host" for the
// helper container). Writes go through openat2 with RESOLVE_NO_SYMLINKS|RESOLVE_BENEATH, so
// a component swapped for a symlink after validation fails instead of being followed.
type linuxDataRootFS struct {
	hostRoot      string
	mountinfoPath string
}

// dataRootOpenat2 is unix.Openat2, a variable so a test can play the seccomp profile that
// refuses it.
var dataRootOpenat2 = unix.Openat2

// dataRootOpenat2Unavailable reports an openat2 the kernel lacks (ENOSYS) or a seccomp
// profile refuses (Docker's default answers EPERM); both take the per-component walk.
func dataRootOpenat2Unavailable(err error) bool {
	return errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM)
}

func newDataRootFS(hostRoot string) (dataRootFS, error) {
	if hostRoot == "" {
		hostRoot = "/"
	}
	return &linuxDataRootFS{hostRoot: filepath.Clean(hostRoot), mountinfoPath: "/proc/self/mountinfo"}, nil
}

func (f *linuxDataRootFS) real(p string) string {
	return filepath.Join(f.hostRoot, filepath.FromSlash(p))
}

func (f *linuxDataRootFS) lstat(p string) (dataRootFileInfo, error) {
	fi, err := os.Lstat(f.real(p))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return dataRootFileInfo{}, nil
	}
	if err != nil {
		return dataRootFileInfo{}, err
	}
	info := dataRootFileInfo{Exists: true, Dir: fi.IsDir(), Symlink: fi.Mode()&fs.ModeSymlink != 0, Mode: fi.Mode()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		info.UID = st.Uid
	}
	return info, nil
}

func (f *linuxDataRootFS) readlink(p string) (string, error) {
	return os.Readlink(f.real(p))
}

// dataRootErrno maps a resolution errno to the closed code set.
func dataRootErrno(err error, p string) error {
	switch {
	case errors.Is(err, unix.ELOOP), errors.Is(err, unix.EXDEV):
		return &dataRootOpError{Code: dataRootCodeSymlinkInPath, Msg: p}
	case errors.Is(err, unix.ENOENT):
		return &dataRootOpError{Code: dataRootCodeMissing, Msg: p}
	case errors.Is(err, unix.ENOTDIR):
		return &dataRootOpError{Code: dataRootCodeNotDirectory, Msg: p}
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM), errors.Is(err, unix.EROFS):
		return &dataRootOpError{Code: dataRootCodeNotWritable, Msg: p}
	}
	return err
}

// openDir opens the host directory p as an O_PATH fd with no symlink followed anywhere
// below hostRoot. Without openat2 (before 5.6, or refused by seccomp) it walks one O_NOFOLLOW
// component at a time.
func (f *linuxDataRootFS) openDir(p string) (int, error) {
	rootFd, err := unix.Open(f.hostRoot, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, dataRootErrno(err, "/")
	}
	rel := strings.Trim(path.Clean(p), "/")
	if rel == "" {
		return rootFd, nil
	}
	defer func() { errlog.Log(unix.Close(rootFd)) }()
	fd, err := dataRootOpenat2(rootFd, rel, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_BENEATH,
	})
	if dataRootOpenat2Unavailable(err) {
		return openDirByComponent(rootFd, rel)
	}
	if err != nil {
		return -1, dataRootErrno(err, p)
	}
	return fd, nil
}

// openDirByComponent is the pre-5.6 fallback: each component is opened relative to the
// previous fd with O_NOFOLLOW, and ".." never appears because p is clean.
func openDirByComponent(rootFd int, rel string) (int, error) {
	cur, err := unix.Dup(rootFd)
	if err != nil {
		return -1, err
	}
	for _, c := range strings.Split(rel, "/") {
		next, err := unix.Openat(cur, c, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			var st unix.Stat_t
			if unix.Fstatat(cur, c, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK {
				err = unix.ELOOP
			}
			errlog.Log(unix.Close(cur))
			return -1, dataRootErrno(err, "/"+rel)
		}
		errlog.Log(unix.Close(cur))
		cur = next
	}
	return cur, nil
}

// openBeneath opens name inside dirFd with no symlink followed, falling back to a plain
// O_NOFOLLOW openat where openat2 is missing or refused; name is a single component.
func openBeneath(dirFd int, name string, flags int, mode uint32) (int, error) {
	fd, err := dataRootOpenat2(dirFd, name, &unix.OpenHow{
		Flags:   uint64(flags) | unix.O_NOFOLLOW | unix.O_CLOEXEC,
		Mode:    uint64(mode),
		Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_BENEATH,
	})
	if dataRootOpenat2Unavailable(err) {
		return unix.Openat(dirFd, name, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC, mode)
	}
	return fd, err
}

// probeWrite creates and removes .mcharbor-probe-<random> inside dir (§ 6.1 item 6).
func (f *linuxDataRootFS) probeWrite(dir string) error {
	dirFd, err := f.openDir(dir)
	if err != nil {
		return err
	}
	defer func() { errlog.Log(unix.Close(dirFd)) }()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return err
	}
	name := ".mcharbor-probe-" + hex.EncodeToString(b[:])
	fd, err := openBeneath(dirFd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o600)
	if err != nil {
		return dataRootErrno(err, dir)
	}
	errlog.Log(unix.Close(fd))
	if err := unix.Unlinkat(dirFd, name, 0); err != nil {
		return dataRootErrno(err, dir)
	}
	return nil
}

// dataRootFSMagic names the statfs magic numbers the checks care about; mountinfo, when it
// covers the path, gives the finer name (fuse.shfs rather than fuse).
var dataRootFSMagic = map[int64]string{
	0xEF53: "ext4", 0x58465342: "xfs", 0x9123683E: "btrfs", 0x2FC12FC1: "zfs", 0x01021994: "tmpfs",
	0x794C7630: "overlay", 0x6969: "nfs", 0x517B: "smb", 0xFF534D42: "cifs", 0xFE534D42: "smb2",
	0x65735546: "fuse", 0x01161970: "gfs2", 0x00C36400: "ceph",
}

func (f *linuxDataRootFS) statfs(dir string) (string, int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(f.real(dir), &st); err != nil {
		return "", 0, err
	}
	name, ok := dataRootFSMagic[int64(st.Type)] //nolint:unconvert // Statfs_t.Type is int64 on amd64 and uint32-ish elsewhere
	if !ok {
		name = "unknown"
	}
	return name, int64(st.Bavail) * int64(st.Bsize), nil //nolint:gosec // block counts fit int64 on every real filesystem
}

// mounts reads mountinfo and, for the helper, keeps only mounts below hostRoot with that
// prefix stripped, so every point is a host path.
func (f *linuxDataRootFS) mounts() ([]dataRootMount, error) {
	data, err := os.ReadFile(f.mountinfoPath)
	if err != nil {
		return nil, err
	}
	all := parseDataRootMounts(string(data))
	if f.hostRoot == "/" {
		return all, nil
	}
	var out []dataRootMount
	for _, m := range all {
		switch {
		case m.Point == f.hostRoot:
			m.Point = "/"
		case strings.HasPrefix(m.Point, f.hostRoot+"/"):
			m.Point = strings.TrimPrefix(m.Point, f.hostRoot)
		default:
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// mkdirBeneath creates rel (one component) in root as 0755 root:root. The root is opened
// with no symlink followed, and an existing directory is accepted unchanged so a reused
// allocation keeps its data and modes.
func (f *linuxDataRootFS) mkdirBeneath(root, rel string) error {
	dirFd, err := f.openDir(root)
	if err != nil {
		return err
	}
	defer func() { errlog.Log(unix.Close(dirFd)) }()
	err = unix.Mkdirat(dirFd, rel, 0o755)
	created := err == nil
	if err != nil && !errors.Is(err, unix.EEXIST) {
		return dataRootErrno(err, path.Join(root, rel))
	}
	fd, err := openBeneath(dirFd, rel, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		var st unix.Stat_t
		if unix.Fstatat(dirFd, rel, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK {
			return &dataRootOpError{Code: dataRootCodeSymlinkInPath, Msg: path.Join(root, rel)}
		}
		return dataRootErrno(err, path.Join(root, rel))
	}
	defer func() { errlog.Log(unix.Close(fd)) }()
	if !created {
		return nil
	}
	if err := unix.Fchmod(fd, 0o755); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if err := unix.Fchown(fd, 0, 0); err != nil {
			return err
		}
	}
	return nil
}

// syncDir fsyncs a directory so a rename inside it survives a crash.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer errlog.Close(d)
	return d.Sync()
}
