// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"iter"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// dataRootMoveResolve is the resolution every move open uses: no symlink, no magic link, nothing
// that escapes the directory fd it starts from.
const dataRootMoveResolve = unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS

const (
	dataRootCopyChunk           = 1 << 20
	dataRootMaxSkipped          = 1000
	dataRootProgressEntries     = 512
	dataRootProgressBytes       = 64 << 20
	dataRootProgressMaxInterval = time.Second
)

// devIno identifies an inode across the walk: hard-link groups and forbidden folders.
type devIno struct{ dev, ino uint64 }

func identity(st *unix.Stat_t) devIno { return devIno{uint64(st.Dev), st.Ino} } //nolint:unconvert // Dev is uint32 on some arches

// progressThrottle sends a Progress frame at most every 512 entries, 64 MiB or second, plus a final one.
type progressThrottle struct {
	fn   func(Progress)
	cur  Progress
	sent Progress
	last time.Time
}

func (p *progressThrottle) add(entries, bytes int64) {
	p.cur.Entries += entries
	p.cur.Bytes += bytes
	if p.fn == nil {
		return
	}
	if p.cur.Entries-p.sent.Entries >= dataRootProgressEntries || p.cur.Bytes-p.sent.Bytes >= dataRootProgressBytes ||
		time.Since(p.last) >= dataRootProgressMaxInterval {
		p.flush()
	}
}

func (p *progressThrottle) flush() {
	if p.fn == nil {
		return
	}
	p.fn(p.cur)
	p.sent, p.last = p.cur, time.Now()
}

// linuxMover performs move ops on the host seen through hostRoot ("/" for an agent, "/host" for the helper).
type linuxMover struct{ hostRoot string }

func newDataRootMover(hostRoot string) (dataRootMover, error) {
	if hostRoot == "" {
		hostRoot = "/"
	}
	return &linuxMover{hostRoot: filepath.Clean(hostRoot)}, nil
}

func closeFd(fd int) { errlog.Log(unix.Close(fd)) }

// mountID names the mount dirFd/name lives on (name "" for dirFd itself), without following a
// final symlink. A bind of a folder or a single file on the same filesystem keeps st_dev, so only
// the mount ID shows it. statx carries it since Linux 5.8; before that /proc/self/fdinfo does.
func mountID(dirFd int, name string) (uint64, error) {
	flags := unix.AT_SYMLINK_NOFOLLOW | unix.AT_NO_AUTOMOUNT
	if name == "" {
		flags |= unix.AT_EMPTY_PATH
	}
	var stx unix.Statx_t
	err := unix.Statx(dirFd, name, flags, unix.STATX_MNT_ID, &stx)
	switch {
	case err == nil && stx.Mask&unix.STATX_MNT_ID != 0:
		return stx.Mnt_id, nil
	case err != nil && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.EPERM):
		return 0, err
	}
	if name == "" {
		return fdinfoMountID(dirFd)
	}
	fd, err := unix.Openat(dirFd, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	defer closeFd(fd)
	return fdinfoMountID(fd)
}

// fdinfoMountID reads the mnt_id line of /proc/self/fdinfo/<fd> (Linux 3.15+).
func fdinfoMountID(fd int) (uint64, error) {
	raw, err := os.ReadFile("/proc/self/fdinfo/" + strconv.Itoa(fd))
	if err != nil {
		return 0, err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			return strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		}
	}
	return 0, opErr(dataRootCodeFailed, "no mount id for fd "+strconv.Itoa(fd))
}

// checkMount refuses dirFd/name (dirFd itself for "") when it is not on the item's mount: a mount
// anywhere inside an item would let a copy read, or a delete remove, files outside it.
func checkMount(dirFd int, name, rel string, want uint64) error {
	got, err := mountID(dirFd, name)
	if err != nil {
		return dataRootErrno(err, rel)
	}
	if got != want {
		return opErr(dataRootCodeInUse, "a filesystem is mounted at "+rel)
	}
	return nil
}

// dataRootWarnTrustedXattrsUnseen is a copy warning: the agent runs without CAP_SYS_ADMIN (the
// local helper container), so the kernel hides trusted.* xattrs from it and neither the copy nor
// verify can see whether the old copy had any.
const dataRootWarnTrustedXattrsUnseen = "trusted_xattrs_unseen"

// copyStrippedXattr is never copied: a file capability on the new copy would grant privileges
// nobody reviewed on the new root, so the copy drops it and reports the path instead.
const copyStrippedXattr = "security.capability"

// strippedFileMode is the mode a regular file gets on the new copy: setuid and setgid dropped
// for the same reason. Folders keep setgid, which only decides the group of new files.
func strippedFileMode(mode uint32) uint32 { return mode &^ 0o6000 }

// strippedExpectation is what verify expects of the new copy of e: a regular file without its
// file capability and setuid/setgid bits. The manifest keeps e itself, the old copy as it is.
func strippedExpectation(e manifestEntry) manifestEntry {
	if e.Type != manifestTypeFile {
		return e
	}
	e.Mode = strippedFileMode(e.Mode)
	e.Xattrs = slices.DeleteFunc(slices.Clone(e.Xattrs), func(x xattrDigest) bool { return x.Name == copyStrippedXattr })
	if len(e.Xattrs) == 0 {
		e.Xattrs = nil
	}
	return e
}

// dataRootSeesTrustedXattrs reports whether this process holds CAP_SYS_ADMIN, without which the
// kernel leaves trusted.* names out of listxattr: the local helper runs without it, so a trusted.*
// xattr on the old copy is neither copied nor seen by verify, and the copy says so as a warning.
var dataRootSeesTrustedXattrs = func() bool {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "CapEff:"); ok {
			caps, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			return err == nil && caps&(1<<unix.CAP_SYS_ADMIN) != 0
		}
	}
	return false
}

// openRoot opens the absolute host path p as a readable directory with no symlink followed in
// any component. Without openat2 it walks one O_NOFOLLOW component at a time.
func (m *linuxMover) openRoot(p string) (int, error) {
	base, err := unix.Open(m.hostRoot, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, dataRootErrno(err, "/")
	}
	defer closeFd(base)
	rel := strings.Trim(path.Clean(p), "/")
	if rel == "" {
		fd, err := unix.Openat(base, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		return fd, dataRootErrnoOrNil(err, p)
	}
	fd, err := dataRootOpenat2(base, rel, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC,
		Resolve: dataRootMoveResolve,
	})
	if dataRootOpenat2Unavailable(err) {
		pfd, err := openDirByComponent(base, rel)
		if err != nil {
			return -1, err
		}
		defer closeFd(pfd)
		fd, err = unix.Openat(pfd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		return fd, dataRootErrnoOrNil(err, p)
	}
	if errors.Is(err, unix.ENOTDIR) {
		// O_DIRECTORY|O_NOFOLLOW on a final symlink answers ENOTDIR, not ELOOP.
		var st unix.Stat_t
		if unix.Fstatat(base, rel, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK {
			return -1, opErr(dataRootCodeSymlinkInPath, p)
		}
	}
	return fd, dataRootErrnoOrNil(err, p)
}

func dataRootErrnoOrNil(err error, p string) error {
	if err == nil {
		return nil
	}
	return dataRootErrno(err, p)
}

// openChild opens one component inside dirFd: openat2 with the move resolution, else O_NOFOLLOW openat.
func openChild(dirFd int, name string, flags int, mode uint32) (int, error) {
	how := &unix.OpenHow{Flags: uint64(flags) | unix.O_NOFOLLOW | unix.O_CLOEXEC, Resolve: dataRootMoveResolve} //nolint:gosec // flags are small positive constants
	if flags&unix.O_CREAT != 0 {
		how.Mode = uint64(mode)
	}
	fd, err := dataRootOpenat2(dirFd, name, how)
	if dataRootOpenat2Unavailable(err) {
		return unix.Openat(dirFd, name, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC, mode)
	}
	return fd, err
}

// openRel opens a multi-component path beneath dirFd; the fallback opens every parent O_NOFOLLOW.
func openRel(dirFd int, rel string, flags int) (int, error) {
	if rel == "." {
		return unix.Openat(dirFd, ".", flags|unix.O_CLOEXEC, 0)
	}
	fd, err := dataRootOpenat2(dirFd, rel, &unix.OpenHow{Flags: uint64(flags) | unix.O_NOFOLLOW | unix.O_CLOEXEC, Resolve: dataRootMoveResolve}) //nolint:gosec // flags are small positive constants
	if !dataRootOpenat2Unavailable(err) {
		return fd, err
	}
	parent, name := path.Split(rel)
	cur := dirFd
	if parent = strings.Trim(parent, "/"); parent != "" {
		if cur, err = openDirByComponent(dirFd, parent); err != nil {
			return -1, err
		}
		defer closeFd(cur)
	}
	return unix.Openat(cur, name, flags|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

// openItem opens root/rel as a directory, naming a symlink, a missing folder or a file by code.
func openItem(rootFd int, rel string) (int, error) {
	fd, err := openChild(rootFd, rel, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err == nil {
		return fd, nil
	}
	var st unix.Stat_t
	if unix.Fstatat(rootFd, rel, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return -1, opErr(dataRootCodeSymlinkInPath, rel)
	}
	return -1, dataRootErrno(err, rel)
}

// readNames lists a directory through a fresh fd for ".", so the caller's offset is untouched, sorted.
func readNames(dirFd int) ([]string, error) {
	fd, err := unix.Openat(dirFd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	var names []string
	buf := make([]byte, 64<<10)
	for {
		n, err := unix.Getdents(fd, buf)
		if err != nil {
			closeFd(fd)
			return nil, err
		}
		if n <= 0 {
			break
		}
		_, _, names = unix.ParseDirent(buf[:n], -1, names)
	}
	closeFd(fd)
	slices.Sort(names)
	return names, nil
}

func readLink(dirFd int, name string) (string, error) {
	for size := 256; size <= 1<<16; size *= 4 {
		buf := make([]byte, size)
		n, err := unix.Readlinkat(dirFd, name, buf)
		if err != nil {
			return "", err
		}
		if n < size {
			return string(buf[:n]), nil
		}
	}
	return "", opErr(dataRootCodeFailed, "link target too long: "+name)
}

func xattrNames(fd int) ([]string, error) {
	for range 3 {
		size, err := unix.Flistxattr(fd, nil)
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if size == 0 {
			return nil, nil
		}
		buf := make([]byte, size)
		n, err := unix.Flistxattr(fd, buf)
		if errors.Is(err, unix.ERANGE) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var names []string
		for _, s := range strings.Split(string(buf[:n]), "\x00") {
			if s != "" {
				names = append(names, s)
			}
		}
		slices.Sort(names)
		return names, nil
	}
	return nil, opErr(dataRootCodeFailed, "xattr list keeps changing")
}

func xattrValue(fd int, name string) ([]byte, error) {
	for range 3 {
		size, err := unix.Fgetxattr(fd, name, nil)
		if err != nil {
			return nil, err
		}
		buf := make([]byte, size)
		n, err := unix.Fgetxattr(fd, name, buf)
		if errors.Is(err, unix.ERANGE) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return buf[:n], nil
	}
	return nil, opErr(dataRootCodeFailed, "xattr "+name+" keeps changing")
}

// copier holds one copy's state; links maps an inode with more than one name to its first copied path.
type copier struct {
	ctx      context.Context //nolint:containedctx // one copy's lifetime: the struct is built and dropped inside a single call and its recursive steps share that call's cancellation
	dev      uint64
	mnt      uint64
	dstItem  int
	links    map[devIno]string
	skipped  []string
	stripped []string
	progress progressThrottle
	buf      []byte
}

// copyItem copies from/rel to to/rel: symlinks as links, special files skipped and listed, hard
// links regrouped, data extents only, then xattrs, owner, mode and times, folders after their children.
func (m *linuxMover) copyItem(ctx context.Context, from, to, rel string, resume bool, created func() error, progress func(Progress)) (CopyResult, error) {
	if ctx.Err() != nil {
		return CopyResult{}, opErr(dataRootCodeCancelled, "")
	}
	srcRoot, err := m.openRoot(from)
	if err != nil {
		return CopyResult{}, err
	}
	defer closeFd(srcRoot)
	dstRoot, err := m.openRoot(to)
	if err != nil {
		return CopyResult{}, err
	}
	defer closeFd(dstRoot)
	src, err := openItem(srcRoot, rel)
	if err != nil {
		return CopyResult{}, err
	}
	defer closeFd(src)
	var st unix.Stat_t
	if err := unix.Fstat(src, &st); err != nil {
		return CopyResult{}, err
	}
	mnt, err := mountID(src, "")
	if err != nil {
		return CopyResult{}, err
	}
	if err := prepareTarget(dstRoot, rel, resume); err != nil {
		return CopyResult{}, err
	}
	if created != nil {
		if err := created(); err != nil {
			// Nothing is in the new folder yet, so it can go again without a journal claiming it.
			errlog.Log(unix.Unlinkat(dstRoot, rel, unix.AT_REMOVEDIR))
			return CopyResult{}, err
		}
	}
	dst, err := openItem(dstRoot, rel)
	if err != nil {
		return CopyResult{}, err
	}
	defer closeFd(dst)
	c := &copier{ctx: ctx, dev: uint64(st.Dev), mnt: mnt, dstItem: dst, links: map[devIno]string{}, skipped: []string{}, //nolint:unconvert // Dev width varies by arch
		stripped: []string{}, progress: progressThrottle{fn: progress}, buf: make([]byte, dataRootCopyChunk)}
	if err := c.dir(src, dst, ""); err != nil {
		return CopyResult{}, err
	}
	if err := c.meta(src, dst, dstRoot, rel, "", &st); err != nil {
		return CopyResult{}, err
	}
	// One syncfs makes the whole copy durable before the journal says copied.
	if err := unix.Syncfs(dst); err != nil {
		return CopyResult{}, err
	}
	c.progress.add(1, 0)
	c.progress.flush()
	res := CopyResult{Entries: c.progress.cur.Entries, Bytes: c.progress.cur.Bytes, Skipped: c.skipped, Stripped: c.stripped, Warnings: []Check{}}
	if !dataRootSeesTrustedXattrs() {
		res.Warnings = append(res.Warnings, Check{Code: dataRootWarnTrustedXattrsUnseen})
	}
	return res, nil
}

// prepareTarget creates to/rel itself, so whatever a rollback removes is the copy's own. Anything
// already there is target_exists, untouched; only on resume (a kill between this item's create and
// its journal) is an empty real folder removed and created again, and rmdir refuses one that is not
// empty or is a mount point.
func prepareTarget(dstRoot int, rel string, resume bool) error {
	if err := dataRootCrash("copy:before-create"); err != nil {
		return err
	}
	err := unix.Mkdirat(dstRoot, rel, 0o700)
	if !errors.Is(err, unix.EEXIST) {
		return dataRootErrnoOrNil(err, rel)
	}
	if !resume {
		return opErr(dataRootCodeTargetExists, rel)
	}
	if err := prepareTargetCheck(dstRoot, rel); err != nil {
		return err
	}
	if err := unix.Unlinkat(dstRoot, rel, unix.AT_REMOVEDIR); err != nil {
		if errors.Is(err, unix.ENOTEMPTY) || errors.Is(err, unix.EEXIST) || errors.Is(err, unix.EBUSY) || errors.Is(err, unix.ENOTDIR) {
			return opErr(dataRootCodeTargetExists, rel)
		}
		return dataRootErrno(err, rel)
	}
	err = unix.Mkdirat(dstRoot, rel, 0o700)
	if errors.Is(err, unix.EEXIST) {
		return opErr(dataRootCodeTargetExists, rel)
	}
	return dataRootErrnoOrNil(err, rel)
}

func joinRel(rel, name string) string {
	if rel == "" {
		return name
	}
	return rel + "/" + name
}

func (c *copier) dir(srcFd, dstFd int, rel string) error {
	names, err := readNames(srcFd)
	if err != nil {
		return err
	}
	for _, name := range names { // bounded by the directory's own listing
		if c.ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		if err := dataRootCrash("copy:entry"); err != nil {
			return err
		}
		childRel := joinRel(rel, name)
		var st unix.Stat_t
		if err := unix.Fstatat(srcFd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return dataRootErrno(err, childRel)
		}
		if err := checkMount(srcFd, name, childRel, c.mnt); err != nil {
			return err
		}
		switch st.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			err = c.subdir(srcFd, dstFd, name, childRel, &st)
		case unix.S_IFREG:
			err = c.file(srcFd, dstFd, name, childRel, &st)
		case unix.S_IFLNK:
			err = c.symlink(srcFd, dstFd, name, &st)
		default:
			if len(c.skipped) < dataRootMaxSkipped {
				c.skipped = append(c.skipped, childRel)
			}
			continue
		}
		if err != nil {
			return err
		}
		c.progress.add(1, 0)
	}
	return nil
}

func (c *copier) subdir(srcFd, dstFd int, name, rel string, st *unix.Stat_t) error {
	if uint64(st.Dev) != c.dev { //nolint:unconvert // Dev width varies by arch
		return opErr(dataRootCodeInUse, "a filesystem is mounted at "+rel)
	}
	s, err := openChild(srcFd, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return dataRootErrno(err, rel)
	}
	defer closeFd(s)
	if err := sameInode(s, st, rel); err != nil {
		return err
	}
	if err := checkMount(s, "", rel, c.mnt); err != nil {
		return err
	}
	if err := unix.Mkdirat(dstFd, name, 0o700); err != nil {
		return dataRootErrno(err, rel)
	}
	d, err := openChild(dstFd, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return dataRootErrno(err, rel)
	}
	defer closeFd(d)
	if err := c.dir(s, d, rel); err != nil {
		return err
	}
	return c.meta(s, d, dstFd, name, rel, st)
}

// sameInode refuses an entry swapped between the stat and the open.
func sameInode(fd int, st *unix.Stat_t, rel string) error {
	var now unix.Stat_t
	if err := unix.Fstat(fd, &now); err != nil {
		return err
	}
	if now.Dev != st.Dev || now.Ino != st.Ino {
		return opErr(dataRootCodeFailed, rel+" changed during the move")
	}
	return nil
}

func (c *copier) file(srcFd, dstFd int, name, rel string, st *unix.Stat_t) error {
	if st.Nlink > 1 {
		key := identity(st)
		if first, ok := c.links[key]; ok {
			return dataRootErrnoOrNil(unix.Linkat(c.dstItem, first, dstFd, name, 0), rel)
		}
		c.links[key] = rel
	}
	s, err := openChild(srcFd, name, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return dataRootErrno(err, rel)
	}
	defer closeFd(s)
	if err := sameInode(s, st, rel); err != nil {
		return err
	}
	if err := checkMount(s, "", rel, c.mnt); err != nil {
		return err
	}
	d, err := openChild(dstFd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o600)
	if err != nil {
		return dataRootErrno(err, rel)
	}
	defer closeFd(d)
	if err := c.data(s, d, st.Size, rel); err != nil {
		return err
	}
	if err := unix.Ftruncate(d, st.Size); err != nil {
		return err
	}
	return c.meta(s, d, dstFd, name, rel, st)
}

// data copies only the data extents (SEEK_DATA/SEEK_HOLE), so holes stay holes; a filesystem
// without extent seeking gets a plain full copy.
func (c *copier) data(s, d int, size int64, rel string) error {
	off := int64(0)
	for off < size {
		start, err := unix.Seek(s, off, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) {
			return nil
		}
		end := size
		switch {
		case errors.Is(err, unix.EINVAL), errors.Is(err, unix.EOPNOTSUPP):
			start = off
		case err != nil:
			return err
		default:
			if hole, err := unix.Seek(s, start, unix.SEEK_HOLE); err == nil && hole < size {
				end = hole
			}
		}
		if start >= size {
			return nil
		}
		if err := c.span(s, d, start, end, rel); err != nil {
			return err
		}
		off = end
	}
	return nil
}

func (c *copier) span(s, d int, pos, end int64, rel string) error {
	for pos < end {
		if c.ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		n, err := unix.Pread(s, c.buf[:min(int64(len(c.buf)), end-pos)], pos)
		if err != nil {
			return err
		}
		if n == 0 {
			return opErr(dataRootCodeFailed, rel+" shrank during the move")
		}
		for w := 0; w < n; {
			k, err := unix.Pwrite(d, c.buf[w:n], pos+int64(w))
			if err != nil {
				if errors.Is(err, unix.ENOSPC) {
					return opErr(dataRootCodeNoSpace, rel)
				}
				return err
			}
			w += k
		}
		pos += int64(n)
		c.progress.add(0, int64(n))
	}
	return nil
}

func (c *copier) symlink(srcFd, dstFd int, name string, st *unix.Stat_t) error {
	target, err := readLink(srcFd, name)
	if err != nil {
		return err
	}
	if err := unix.Symlinkat(target, dstFd, name); err != nil {
		return err
	}
	if err := unix.Fchownat(dstFd, name, int(st.Uid), int(st.Gid), unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	return unix.UtimesNanoAt(dstFd, name, []unix.Timespec{st.Atim, st.Mtim}, unix.AT_SYMLINK_NOFOLLOW)
}

// meta applies owner, xattrs (POSIX ACLs included), mode and times in that order: chown clears
// setuid and file capabilities, so it goes first, and times go last because every write moves them.
// A regular file loses its file capability and setuid/setgid bits (rel is then listed as stripped).
func (c *copier) meta(s, d, parentFd int, name, rel string, st *unix.Stat_t) error {
	if err := unix.Fchown(d, int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	names, err := xattrNames(s)
	if err != nil {
		return err
	}
	mode := st.Mode & 0o7777
	stripped := false
	if st.Mode&unix.S_IFMT == unix.S_IFREG {
		stripped = strippedFileMode(mode) != mode
		mode = strippedFileMode(mode)
	}
	for _, x := range names {
		if x == copyStrippedXattr && st.Mode&unix.S_IFMT == unix.S_IFREG {
			stripped = true
			continue
		}
		val, err := xattrValue(s, x)
		if err != nil {
			return err
		}
		if err := unix.Fsetxattr(d, x, val, 0); err != nil {
			return opErr(dataRootCodeFailed, "the new root does not keep extended attribute "+x+": "+err.Error())
		}
	}
	if stripped && len(c.stripped) < dataRootMaxSkipped {
		c.stripped = append(c.stripped, rel)
	}
	if err := unix.Fchmod(d, mode); err != nil {
		return err
	}
	return unix.UtimesNanoAt(parentFd, name, []unix.Timespec{st.Atim, st.Mtim}, unix.AT_SYMLINK_NOFOLLOW)
}

// walkOpts adds what checkOld and removal need: inodes that must not appear in the tree, a byte
// counter, and statOnly for a pre-flight pass that reads no content.
type walkOpts struct {
	forbid   map[devIno]bool
	bytes    func(int64)
	statOnly bool
}

func (m *linuxMover) walk(ctx context.Context, root, rel string) iter.Seq2[manifestEntry, error] {
	return m.walkWith(ctx, root, rel, walkOpts{})
}

// walkWith yields one manifest entry per name under root/rel in walk order, from fds it opens
// itself. Content is hashed by contentHash (data extents only); a later name of a hard-linked
// inode carries HardLink instead of a second hash. A mount anywhere inside the item is in_use.
func (m *linuxMover) walkWith(ctx context.Context, root, rel string, o walkOpts) iter.Seq2[manifestEntry, error] {
	return func(yield func(manifestEntry, error) bool) {
		rootFd, err := m.openRoot(root)
		if err != nil {
			yield(manifestEntry{}, err)
			return
		}
		defer closeFd(rootFd)
		fd, err := openItem(rootFd, rel)
		if err != nil {
			yield(manifestEntry{}, err)
			return
		}
		defer closeFd(fd)
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			yield(manifestEntry{}, err)
			return
		}
		mnt, err := mountID(fd, "")
		if err != nil {
			yield(manifestEntry{}, err)
			return
		}
		w := &walker{ctx: ctx, o: o, dev: uint64(st.Dev), mnt: mnt, links: map[devIno]string{}, buf: make([]byte, dataRootCopyChunk)} //nolint:unconvert // Dev width varies by arch
		if o.forbid[identity(&st)] {
			yield(manifestEntry{}, opErr(dataRootCodeInUse, path.Join(root, rel)))
			return
		}
		e, err := w.entry(fd, ".", &st, manifestTypeDir)
		if !yield(e, err) || err != nil {
			return
		}
		w.dir(fd, "", yield)
	}
}

type walker struct {
	ctx   context.Context //nolint:containedctx // one tree walk's lifetime: built and dropped inside a single call and its recursive steps share that call's cancellation
	o     walkOpts
	dev   uint64
	mnt   uint64
	links map[devIno]string
	buf   []byte
}

func (w *walker) entry(fd int, rel string, st *unix.Stat_t, typ string) (manifestEntry, error) {
	e := manifestEntry{Path: rel, Type: typ, Mode: st.Mode & 0o7777, UID: st.Uid, GID: st.Gid, MtimeNs: st.Mtim.Nano()}
	if w.o.statOnly {
		return e, nil
	}
	names, err := xattrNames(fd)
	if err != nil {
		return e, err
	}
	for _, n := range names {
		v, err := xattrValue(fd, n)
		if err != nil {
			return e, err
		}
		sum := sha256.Sum256(v)
		e.Xattrs = append(e.Xattrs, xattrDigest{Name: n, Sha256: hex.EncodeToString(sum[:])})
	}
	return e, nil
}

func (w *walker) dir(fd int, rel string, yield func(manifestEntry, error) bool) bool {
	names, err := readNames(fd)
	if err != nil {
		yield(manifestEntry{}, err)
		return false
	}
	for _, name := range names { // bounded by the directory's own listing
		if w.ctx.Err() != nil {
			yield(manifestEntry{}, opErr(dataRootCodeCancelled, ""))
			return false
		}
		childRel := joinRel(rel, name)
		var st unix.Stat_t
		if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			yield(manifestEntry{}, dataRootErrno(err, childRel))
			return false
		}
		if err := checkMount(fd, name, childRel, w.mnt); err != nil {
			yield(manifestEntry{}, err)
			return false
		}
		var e manifestEntry
		switch st.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			if uint64(st.Dev) != w.dev || w.o.forbid[identity(&st)] { //nolint:unconvert // Dev width varies by arch
				yield(manifestEntry{}, opErr(dataRootCodeInUse, childRel))
				return false
			}
			if !w.subdir(fd, name, childRel, &st, yield) {
				return false
			}
			continue
		case unix.S_IFREG:
			e, err = w.file(fd, name, childRel, &st)
		case unix.S_IFLNK:
			e = manifestEntry{Path: childRel, Type: manifestTypeSymlink, Mode: st.Mode & 0o7777, UID: st.Uid, GID: st.Gid, MtimeNs: st.Mtim.Nano()}
			e.Link, err = readLink(fd, name)
		default:
			continue
		}
		if err != nil {
			yield(manifestEntry{}, err)
			return false
		}
		if !yield(e, nil) {
			return false
		}
	}
	return true
}

func (w *walker) subdir(fd int, name, rel string, st *unix.Stat_t, yield func(manifestEntry, error) bool) bool {
	cfd, err := openChild(fd, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		yield(manifestEntry{}, dataRootErrno(err, rel))
		return false
	}
	defer closeFd(cfd)
	if err := sameInode(cfd, st, rel); err != nil {
		yield(manifestEntry{}, err)
		return false
	}
	if err := checkMount(cfd, "", rel, w.mnt); err != nil {
		yield(manifestEntry{}, err)
		return false
	}
	e, err := w.entry(cfd, rel, st, manifestTypeDir)
	if err != nil {
		yield(manifestEntry{}, err)
		return false
	}
	if !yield(e, nil) {
		return false
	}
	return w.dir(cfd, rel, yield)
}

func (w *walker) file(dirFd int, name, rel string, st *unix.Stat_t) (manifestEntry, error) {
	base := manifestEntry{Path: rel, Type: manifestTypeFile, Mode: st.Mode & 0o7777, UID: st.Uid, GID: st.Gid,
		Size: st.Size, MtimeNs: st.Mtim.Nano(), Blocks: st.Blocks}
	if st.Nlink > 1 {
		key := identity(st)
		if first, ok := w.links[key]; ok {
			base.HardLink = first
			return base, nil
		}
		w.links[key] = rel
	}
	if w.o.statOnly {
		return base, nil
	}
	fd, err := openChild(dirFd, name, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return base, dataRootErrno(err, rel)
	}
	defer closeFd(fd)
	if err := sameInode(fd, st, rel); err != nil {
		return base, err
	}
	if err := checkMount(fd, "", rel, w.mnt); err != nil {
		return base, err
	}
	e, err := w.entry(fd, rel, st, manifestTypeFile)
	if err != nil {
		return base, err
	}
	e.Size, e.Blocks = base.Size, base.Blocks
	if e.Sha256, err = w.contentHash(fd, st.Size); err != nil {
		return e, err
	}
	return e, nil
}

// contentBlock is the grid contentHash reads a file on.
const contentBlock = 4096

// contentHash hashes what a file holds without reading its holes: for every 4 KiB block that is
// not all zeros, its offset, length and bytes, then the size. Only data extents are read
// (SEEK_DATA/SEEK_HOLE), so an 8 EiB sparse file costs what its data costs; and a hole and a
// written block of zeros hash alike, so a target with another allocation granularity still
// verifies. Where the hole layout went (a sparse file copied dense) is the Blocks check's job.
func (w *walker) contentHash(fd int, size int64) (string, error) {
	h := sha256.New()
	done := int64(0)
	for off := int64(0); off < size; {
		start, err := unix.Seek(fd, off, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) {
			break
		}
		end := size
		switch {
		case errors.Is(err, unix.EINVAL), errors.Is(err, unix.EOPNOTSUPP):
			start = off
		case err != nil:
			return "", err
		default:
			if hole, err := unix.Seek(fd, start, unix.SEEK_HOLE); err == nil && hole < size {
				end = hole
			}
		}
		if start >= size {
			break
		}
		start = max(start&^(contentBlock-1), done)
		end = min((end+contentBlock-1)&^(contentBlock-1), size)
		if err := w.hashSpan(fd, h, start, end); err != nil {
			return "", err
		}
		done, off = end, end
	}
	var tail [9]byte
	tail[0] = 'S'
	binary.BigEndian.PutUint64(tail[1:], uint64(size)) //nolint:gosec // a file size is never negative
	h.Write(tail[:])
	return hex.EncodeToString(h.Sum(nil)), nil
}

// hashSpan feeds the non-zero blocks of [pos, end) to h; pos is on the block grid.
func (w *walker) hashSpan(fd int, h hash.Hash, pos, end int64) error {
	var zero [contentBlock]byte
	var head [13]byte
	head[0] = 'D'
	for pos < end {
		if w.ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		n, err := unix.Pread(fd, w.buf[:min(int64(len(w.buf)), end-pos)], pos)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		for i := 0; i < n; i += contentBlock {
			blk := w.buf[i:min(i+contentBlock, n)]
			if bytes.Equal(blk, zero[:len(blk)]) {
				continue
			}
			binary.BigEndian.PutUint64(head[1:9], uint64(pos)+uint64(i)) //nolint:gosec // offsets are never negative
			binary.BigEndian.PutUint32(head[9:], uint32(len(blk)))       //nolint:gosec // at most contentBlock
			h.Write(head[:])
			h.Write(blk)
		}
		pos += int64(n)
		if w.o.bytes != nil {
			w.o.bytes(int64(n))
		}
	}
	return nil
}

// verifyItem compares the old and new item trees from fresh fds and writes the old tree's
// entries to w; allocated blocks are compared too, so a sparse file copied dense fails.
func (m *linuxMover) verifyItem(ctx context.Context, from, to, rel string, w *manifestWriter, progress func(Progress)) (int64, []string, error) {
	th := progressThrottle{fn: progress}
	o := walkOpts{bytes: func(n int64) { th.add(0, n) }}
	n, mism, err := mergeManifest(ctx, m.walkWith(ctx, from, rel, o), m.walkWith(ctx, to, rel, o),
		func(a, b manifestEntry) []string { return diffManifestEntry(strippedExpectation(a), b, true) },
		func(e manifestEntry) error { th.add(1, 0); return w.write(e) })
	th.flush()
	return n, mism, err
}

// identities resolves each path with no symlink followed; one that cannot be opened has nothing to protect.
func (m *linuxMover) identities(paths []string) map[devIno]bool {
	out := map[devIno]bool{}
	for _, p := range paths {
		fd, err := m.openRoot(p)
		if err != nil {
			continue
		}
		var st unix.Stat_t
		if unix.Fstat(fd, &st) == nil {
			out[identity(&st)] = true
		}
		closeFd(fd)
	}
	return out
}

// checkOld re-hashes the sealed old copy against its manifest (gate G4) and refuses a tree that
// reaches the new root through a bind or alias.
func (m *linuxMover) checkOld(ctx context.Context, root, rel string, manifest io.Reader, avoid []string) ([]string, error) {
	o := walkOpts{forbid: m.identities(avoid)}
	_, mism, err := mergeManifest(ctx, readManifestLines(manifest), m.walkWith(ctx, root, rel, o), diffSealedEntry, nil)
	return mism, err
}

// applyModes sets every manifest entry's mode, write bits removed when seal is set. A missing
// entry is skipped on unseal, so a rollback still restores what is there.
func (m *linuxMover) applyModes(ctx context.Context, root, rel string, manifest io.Reader, seal bool) error {
	rootFd, err := m.openRoot(root)
	if err != nil {
		return err
	}
	defer closeFd(rootFd)
	item, err := openItem(rootFd, rel)
	if err != nil {
		return err
	}
	defer closeFd(item)
	for e, err := range readManifestLines(manifest) {
		if err != nil {
			return err
		}
		if e.Type == manifestTypeSymlink {
			continue
		}
		if ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		if err := dataRootCrash("modes:entry"); err != nil {
			return err
		}
		flags := unix.O_RDONLY | unix.O_NONBLOCK
		if e.Type == manifestTypeDir {
			flags |= unix.O_DIRECTORY
		}
		fd, err := openRel(item, e.Path, flags)
		if errors.Is(err, unix.ENOENT) && !seal {
			continue
		}
		if err != nil {
			return dataRootErrno(err, e.Path)
		}
		mode := e.Mode
		if seal {
			mode = sealedMode(mode)
		}
		err = unix.Fchmod(fd, mode)
		closeFd(fd)
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *linuxMover) itemState(root, rel string) (bool, bool, error) {
	rootFd, err := m.openRoot(root)
	if err != nil {
		return false, false, err
	}
	defer closeFd(rootFd)
	var st unix.Stat_t
	err = unix.Fstatat(rootFd, rel, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return false, false, nil
	}
	if err != nil {
		return false, false, dataRootErrno(err, rel)
	}
	if st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return false, false, opErr(dataRootCodeSymlinkInPath, path.Join(root, rel))
	}
	return true, st.Mode&unix.S_IFMT == unix.S_IFDIR, nil
}

// removeItem deletes root/rel bottom-up without following anything. It first scans every folder,
// so a mount or a forbidden inode (the other copy) refuses the removal before one name is unlinked.
func (m *linuxMover) removeItem(ctx context.Context, root, rel string, avoid []string, progress func(Progress)) (int64, error) {
	exists, dir, err := m.itemState(root, rel)
	if err != nil || !exists {
		return 0, err
	}
	if !dir {
		return 0, opErr(dataRootCodeNotDirectory, path.Join(root, rel))
	}
	forbid := m.identities(avoid)
	for _, err := range m.walkWith(ctx, root, rel, walkOpts{forbid: forbid, statOnly: true}) {
		if err != nil {
			return 0, err
		}
	}
	rootFd, err := m.openRoot(root)
	if err != nil {
		return 0, err
	}
	defer closeFd(rootFd)
	item, err := openItem(rootFd, rel)
	if err != nil {
		return 0, err
	}
	mnt, err := mountID(item, "")
	if err != nil {
		closeFd(item)
		return 0, err
	}
	r := &remover{ctx: ctx, mnt: mnt, progress: progressThrottle{fn: progress}}
	err = r.dir(item, "")
	closeFd(item)
	if err != nil {
		return r.progress.cur.Entries, err
	}
	if err := dataRootCrash("remove:entry"); err != nil {
		return r.progress.cur.Entries, err
	}
	err = unix.Unlinkat(rootFd, rel, unix.AT_REMOVEDIR)
	switch {
	case err == nil:
		r.progress.add(1, 0)
	case errors.Is(err, unix.EBUSY):
		// The item folder is itself a mount point (a dataset per app): its contents are gone, the folder stays.
	case !errors.Is(err, unix.ENOENT):
		return r.progress.cur.Entries, err
	}
	r.progress.flush()
	return r.progress.cur.Entries, nil
}

type remover struct {
	ctx      context.Context //nolint:containedctx // one removal's lifetime: built and dropped inside a single call and its recursive steps share that call's cancellation
	mnt      uint64
	progress progressThrottle
}

// dir removes everything in fd bottom-up; the pre-scan already refused a mount, and each entry is
// checked again so one mounted since stops the removal before anything beneath it is unlinked.
func (r *remover) dir(fd int, rel string) error {
	names, err := readNames(fd)
	if err != nil {
		return err
	}
	for _, name := range names { // bounded by the directory's own listing
		if r.ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		childRel := joinRel(rel, name)
		var st unix.Stat_t
		if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		if err := checkMount(fd, name, childRel, r.mnt); err != nil {
			return err
		}
		flag := 0
		if st.Mode&unix.S_IFMT == unix.S_IFDIR {
			cfd, err := openChild(fd, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
			if err != nil {
				return err
			}
			if err := checkMount(cfd, "", childRel, r.mnt); err != nil {
				closeFd(cfd)
				return err
			}
			err = r.dir(cfd, childRel)
			closeFd(cfd)
			if err != nil {
				return err
			}
			flag = unix.AT_REMOVEDIR
		}
		if err := dataRootCrash("remove:entry"); err != nil {
			return err
		}
		if err := unix.Unlinkat(fd, name, flag); err != nil {
			return err
		}
		r.progress.add(1, 0)
	}
	return nil
}

// measure sizes root/rel for a plan: logical bytes and allocated bytes once per inode, entries
// per name, special files listed as skipped.
func (m *linuxMover) measure(ctx context.Context, root, rel string) (PlanItemResult, error) {
	rootFd, err := m.openRoot(root)
	if err != nil {
		return PlanItemResult{}, err
	}
	defer closeFd(rootFd)
	fd, err := openItem(rootFd, rel)
	if err != nil {
		return PlanItemResult{}, err
	}
	defer closeFd(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return PlanItemResult{}, err
	}
	mnt, err := mountID(fd, "")
	if err != nil {
		return PlanItemResult{}, err
	}
	ms := &measurer{ctx: ctx, dev: uint64(st.Dev), mnt: mnt, seen: map[devIno]bool{}, //nolint:unconvert // Dev width varies by arch
		res: PlanItemResult{Entries: 1, AllocBytes: st.Blocks * 512, Skipped: []string{}}}
	if err := ms.dir(fd, ""); err != nil {
		return PlanItemResult{}, err
	}
	return ms.res, nil
}

type measurer struct {
	ctx  context.Context //nolint:containedctx // one measurement's lifetime: built and dropped inside a single call and its recursive steps share that call's cancellation
	dev  uint64
	mnt  uint64
	seen map[devIno]bool
	res  PlanItemResult
}

func (ms *measurer) dir(fd int, rel string) error {
	names, err := readNames(fd)
	if err != nil {
		return err
	}
	for _, name := range names { // bounded by the directory's own listing
		if ms.ctx.Err() != nil {
			return opErr(dataRootCodeCancelled, "")
		}
		childRel := joinRel(rel, name)
		var st unix.Stat_t
		if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return dataRootErrno(err, childRel)
		}
		if err := checkMount(fd, name, childRel, ms.mnt); err != nil {
			return err
		}
		switch st.Mode & unix.S_IFMT {
		case unix.S_IFDIR:
			if uint64(st.Dev) != ms.dev { //nolint:unconvert // Dev width varies by arch
				return opErr(dataRootCodeInUse, "a filesystem is mounted at "+childRel)
			}
			ms.res.Entries++
			ms.res.AllocBytes += st.Blocks * 512
			cfd, err := openChild(fd, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
			if err != nil {
				return dataRootErrno(err, childRel)
			}
			err = ms.dir(cfd, childRel)
			closeFd(cfd)
			if err != nil {
				return err
			}
		case unix.S_IFREG, unix.S_IFLNK:
			ms.res.Entries++
			key := identity(&st)
			if st.Nlink > 1 && ms.seen[key] {
				continue
			}
			ms.seen[key] = true
			if st.Mode&unix.S_IFMT == unix.S_IFREG {
				ms.res.Bytes += st.Size
			}
			ms.res.AllocBytes += st.Blocks * 512
		default:
			if len(ms.res.Skipped) < dataRootMaxSkipped {
				ms.res.Skipped = append(ms.res.Skipped, childRel)
			}
		}
	}
	return nil
}

// targetExists reports whether anything, an empty folder included, is at root/rel: a copy creates
// the folder itself, so only a missing one is free.
func (m *linuxMover) targetExists(root, rel string) (bool, error) {
	rootFd, err := m.openRoot(root)
	if err != nil {
		return false, err
	}
	defer closeFd(rootFd)
	var st unix.Stat_t
	err = unix.Fstatat(rootFd, rel, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, dataRootErrno(err, rel)
	}
	return true, nil
}

// prepareTargetCheck is nil when to/rel is absent or an empty real folder.
func prepareTargetCheck(dstRoot int, rel string) error {
	var st unix.Stat_t
	err := unix.Fstatat(dstRoot, rel, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return dataRootErrno(err, rel)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return opErr(dataRootCodeTargetExists, rel)
	}
	fd, err := openItem(dstRoot, rel)
	if err != nil {
		return err
	}
	defer closeFd(fd)
	names, err := readNames(fd)
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return opErr(dataRootCodeTargetExists, rel)
	}
	return nil
}

func (m *linuxMover) space(from, to string) (int64, string, bool, error) {
	fromFd, err := m.openRoot(from)
	if err != nil {
		return 0, "", false, err
	}
	defer closeFd(fromFd)
	toFd, err := m.openRoot(to)
	if err != nil {
		return 0, "", false, err
	}
	defer closeFd(toFd)
	var a, b unix.Stat_t
	if err := unix.Fstat(fromFd, &a); err != nil {
		return 0, "", false, err
	}
	if err := unix.Fstat(toFd, &b); err != nil {
		return 0, "", false, err
	}
	var sfs unix.Statfs_t
	if err := unix.Fstatfs(toFd, &sfs); err != nil {
		return 0, "", false, err
	}
	fsType, ok := dataRootFSMagic[int64(sfs.Type)] //nolint:unconvert // Statfs_t.Type width varies by arch
	if !ok {
		fsType = "unknown"
	}
	return int64(sfs.Bavail) * int64(sfs.Bsize), fsType, a.Dev == b.Dev, nil //nolint:gosec // block counts fit int64 on every real filesystem
}

// verifyBoundRoots proves each root bound into the local helper is the folder origin+root names in
// the host's read-only view: both opened with no symlink followed, same st_dev and st_ino. Docker
// resolves a symlinked bind source, so a root swapped for a link would otherwise be copied into or
// deleted from wherever the link points.
func verifyBoundRoots(origin string, roots []string) error {
	m := &linuxMover{hostRoot: "/"}
	for _, root := range roots {
		var ids [2]devIno
		for i, p := range []string{path.Join(origin, root), root} {
			fd, err := m.openRoot(p)
			if dataRootCodeOf(err) == dataRootCodeSymlinkInPath {
				return opErr(dataRootCodeRootMismatch, root+": "+p+" is or passes through a symlink")
			}
			if err != nil {
				return err
			}
			var st unix.Stat_t
			err = unix.Fstat(fd, &st)
			closeFd(fd)
			if err != nil {
				return dataRootErrno(err, p)
			}
			ids[i] = identity(&st)
		}
		if ids[0] != ids[1] {
			return opErr(dataRootCodeRootMismatch, root+" is not the folder "+path.Join(origin, root)+" names")
		}
	}
	return nil
}

// probe writes size bytes of random data to a hidden file in dir, fsyncs it, and returns the
// measured bytes per second. The file is removed on every path out, cancel included.
func (m *linuxMover) probe(ctx context.Context, dir string, size int64) (int64, error) {
	if ctx.Err() != nil {
		return 0, opErr(dataRootCodeCancelled, "")
	}
	dirFd, err := m.openRoot(dir)
	if err != nil {
		return 0, err
	}
	defer closeFd(dirFd)
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return 0, err
	}
	name := ".mcharbor-probe-" + hex.EncodeToString(rnd[:])
	fd, err := openChild(dirFd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0o600)
	if err != nil {
		return 0, dataRootErrno(err, dir)
	}
	defer func() {
		closeFd(fd)
		errlog.Log(unix.Unlinkat(dirFd, name, 0))
	}()
	buf := make([]byte, dataRootCopyChunk)
	if _, err := rand.Read(buf); err != nil {
		return 0, err
	}
	start := time.Now()
	for written := int64(0); written < size; {
		if ctx.Err() != nil {
			return 0, opErr(dataRootCodeCancelled, "")
		}
		n, err := unix.Write(fd, buf[:min(int64(len(buf)), size-written)])
		if err != nil {
			return 0, err
		}
		written += int64(n)
	}
	if err := unix.Fdatasync(fd); err != nil {
		return 0, err
	}
	elapsed := max(time.Since(start), time.Microsecond)
	return int64(float64(size) / elapsed.Seconds()), nil
}
