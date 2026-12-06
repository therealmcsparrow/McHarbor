// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Codes of the closed errorCode set the agent reports for a data root; the host maps each
// to an i18n code and never parses the free-text Error.
const (
	dataRootCodeUnsupported    = "unsupported"
	dataRootCodeInvalidPath    = "invalid_path"
	dataRootCodeNotAbsolute    = "not_absolute"
	dataRootCodeDeniedPath     = "denied_path"
	dataRootCodeNotRootOwned   = "not_root_owned"
	dataRootCodeWorldWritable  = "world_writable"
	dataRootCodeAncestorUnsafe = "ancestor_unsafe"
	dataRootCodeNotDirectory   = "not_directory"
	dataRootCodeMissing        = "missing"
	dataRootCodeNotWritable    = "not_writable"
	dataRootCodeNotMounted     = "not_mounted_in_agent"
	dataRootCodeSymlinkInPath  = "symlink_in_path"
	dataRootCodeNetworkFS      = "network_filesystem"
	dataRootCodeCancelled      = "cancelled"
	dataRootCodeFailed         = "failed"
)

// dataRootMaxPathBytes bounds a root so a stack path built under it stays well inside PATH_MAX.
const dataRootMaxPathBytes = 512

// dataRootMaxSymlinks matches the kernel's MAXSYMLINKS, so a loop ends where open(2) would.
const dataRootMaxSymlinks = 40

// dataRootDenyList holds the system locations a root may not equal, sit inside or sit above;
// "above" matters because a root of /var would let a stack named "run" land in /var/run.
// A component may be a path.Match pattern (/volume*/@docker); such an entry refuses a root above
// it only when a match exists beneath that root. "/" is handled on its own.
var dataRootDenyList = []string{
	"/etc", "/proc", "/sys", "/boot", "/root", "/dev", "/run", "/var/run",
	"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32",
	"/var/lib/docker", "/run/docker", "/run/containerd", "/run/podman",
	"/var/lib/containerd", "/var/lib/containers",
	"/mnt/.ix-apps", "/mnt/user/system", "/volume*/@docker", "/var/lib/vz", "/var/lib/pve-cluster",
	"/mnt/cache/system", "/mnt/disk*/system", "/mnt/user0/system", "/mnt/*/ix-applications",
	"/share/*/Container", "/volume*/@appstore",
	"/var/snap", "/snap", "/var/lib/kubelet", "/var/lib/rancher", "/var/lib/lxd", "/var/lib/incus", "/var/lib/libvirt",
}

// dataRootOpError is a refusal with its closed-set code; Msg is diagnostic text only.
type dataRootOpError struct {
	Code string
	Msg  string
}

func (e *dataRootOpError) Error() string {
	if e.Msg == "" {
		return "data root: " + e.Code
	}
	return "data root: " + e.Code + ": " + e.Msg
}

// dataRootCodeOf returns the closed-set code carried by err, or failed for any other error.
func dataRootCodeOf(err error) string {
	var opErr *dataRootOpError
	if errors.As(err, &opErr) {
		return opErr.Code
	}
	return dataRootCodeFailed
}

// dataRootFileInfo is what the checks need from an lstat; a missing path has Exists false.
type dataRootFileInfo struct {
	Exists  bool
	Dir     bool
	Symlink bool
	UID     uint32
	Mode    fs.FileMode
}

// dataRootMount is one mountinfo line in host paths: Root is the bind source within its
// filesystem, Point the mount point.
type dataRootMount struct {
	Root   string
	Point  string
	FSType string
	Source string
}

// dataRootFS is the host filesystem as the checks see it. Every path is a host path; the
// helper container implementation maps it beneath its read-only /host.
type dataRootFS interface {
	dataRootLinkReader
	probeWrite(dir string) error
	statfs(dir string) (fsType string, free int64, err error)
	mounts() ([]dataRootMount, error)
	mkdirBeneath(root, rel string) error
}

// dataRootLinkReader is the part of dataRootFS the symlink resolver needs.
type dataRootLinkReader interface {
	lstat(p string) (dataRootFileInfo, error)
	readlink(p string) (string, error)
}

// dataRootValidateOptions carries what the checks need beyond the path: the install kind
// for the bind check, the agent's own folders and the daemon's DockerRootDir for the deny list.
type dataRootValidateOptions struct {
	InstallKind string
	ExtraDeny   []string
	DockerRoot  string
	// NoWriteProbe skips the probe write for a helper that sees the host read-only; the result
	// then carries dataRootWarnWriteProbePending and the host probes in a second, writable helper.
	NoWriteProbe bool
}

// dataRootWarnWriteProbePending marks a validation whose write probe was skipped (--no-write-probe);
// the local host strips it once its probe helper has written, so it never reaches an admin.
const dataRootWarnWriteProbePending = "write_probe_pending"

// dataRootLiteralPattern escapes p for path.Match, so a Docker root holding "*" or "[" denies
// only itself rather than every path the pattern would match.
func dataRootLiteralPattern(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch r {
		case '*', '?', '[', ']', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// dataRootDockerDeny returns the Docker root as given and as resolved through fsys, because
// the daemon may name it through a symlink the root's own resolution would walk around.
func dataRootDockerDeny(fsys dataRootLinkReader, dockerRoot string) []string {
	if !strings.HasPrefix(dockerRoot, "/") {
		return nil
	}
	clean := path.Clean(dockerRoot)
	out := []string{dataRootLiteralPattern(clean)}
	if resolved, err := resolveDataRootPath(fsys, clean); err == nil && resolved != clean {
		out = append(out, dataRootLiteralPattern(resolved))
	}
	return out
}

// normaliseDataRootPath applies § 6.1 item 1 to the raw input and returns the cleaned path.
func normaliseDataRootPath(raw string) (string, *Check) {
	if len(raw) > dataRootMaxPathBytes {
		return "", &Check{Code: dataRootCodeInvalidPath}
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "", &Check{Code: dataRootCodeInvalidPath}
		}
	}
	if !strings.HasPrefix(raw, "/") {
		return "", &Check{Code: dataRootCodeNotAbsolute, Detail: raw}
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", &Check{Code: dataRootCodeNotAbsolute, Detail: raw}
		}
	}
	return path.Clean(raw), nil
}

// dataRootComponents splits a clean absolute path; "/" has none.
func dataRootComponents(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// dataRootRel is how a path sits relative to a deny entry.
type dataRootRel int

const (
	dataRootRelNone dataRootRel = iota
	dataRootRelEqual
	dataRootRelInside
	dataRootRelAbove
)

// dataRootGlobMaxEntries caps the names read from one folder, and dataRootGlobMaxOps the lstat
// and readdir calls of one entry's glob; past either the root is refused rather than walked.
const (
	dataRootGlobMaxEntries = 4096
	dataRootGlobMaxOps     = 8192
)

// dataRootDirLister is the optional readdir a filesystem offers for the wildcard glob.
type dataRootDirLister interface {
	readDirNames(dir string, limit int) ([]string, error)
}

// dataRootHostMapper is a filesystem that maps a host path to a local one (the agent's and the
// NAS detector's), which is enough to list a folder with os.
type dataRootHostMapper interface {
	real(p string) string
}

// dataRootRelation reports whether p equals, is inside or is above pattern, matching each
// pattern component with path.Match.
func dataRootRelation(p, pattern string) dataRootRel {
	pc, dc := dataRootComponents(path.Clean(p)), dataRootComponents(path.Clean(pattern))
	if len(dc) == 0 {
		if len(pc) == 0 {
			return dataRootRelEqual
		}
		return dataRootRelNone
	}
	n := min(len(pc), len(dc))
	for i := 0; i < n; i++ {
		if ok, err := path.Match(dc[i], pc[i]); err != nil || !ok {
			return dataRootRelNone
		}
	}
	switch {
	case len(pc) == len(dc):
		return dataRootRelEqual
	case len(pc) > len(dc):
		return dataRootRelInside
	}
	return dataRootRelAbove
}

// dataRootHasWildcard reports whether pattern holds an unescaped path.Match metacharacter;
// an escaped Docker root is literal.
func dataRootHasWildcard(pattern string) bool {
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '*', '?', '[':
			return true
		}
	}
	return false
}

// dataRootUnescape drops path.Match escapes from a component without metacharacters.
func dataRootUnescape(comp string) string {
	if !strings.Contains(comp, "\\") {
		return comp
	}
	var b strings.Builder
	for i := 0; i < len(comp); i++ {
		if comp[i] == '\\' && i+1 < len(comp) {
			i++
		}
		b.WriteByte(comp[i])
	}
	return b.String()
}

// dataRootListDir reads up to limit+1 names of dir through fsys, so the caller can tell an
// oversized folder from a full one.
func dataRootListDir(fsys dataRootLinkReader, dir string, limit int) ([]string, error) {
	if l, ok := fsys.(dataRootDirLister); ok {
		return l.readDirNames(dir, limit)
	}
	m, ok := fsys.(dataRootHostMapper)
	if !ok {
		return nil, errors.New("filesystem cannot list folders")
	}
	f, err := os.Open(m.real(dir))
	if err != nil {
		return nil, err
	}
	names, err := f.Readdirnames(limit + 1)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return names, err
}

// dataRootPatternBeneath reports whether anything matching pattern exists beneath p, which sits
// above it. Symlinked folders are not descended; an unreadable folder, a folder over
// dataRootGlobMaxEntries or a walk over dataRootGlobMaxOps answers true, so doubt refuses.
func dataRootPatternBeneath(fsys dataRootLinkReader, p, pattern string) bool {
	rest := dataRootComponents(path.Clean(pattern))[len(dataRootComponents(path.Clean(p))):]
	dirs := []string{path.Clean(p)}
	ops := 0
	for i, comp := range rest {
		last := i == len(rest)-1
		var next []string
		for _, dir := range dirs {
			var candidates []string
			if dataRootHasWildcard(comp) {
				ops++
				names, err := dataRootListDir(fsys, dir, dataRootGlobMaxEntries)
				if err != nil || len(names) > dataRootGlobMaxEntries {
					return true
				}
				for _, name := range names {
					if ok, err := path.Match(comp, name); err == nil && ok {
						candidates = append(candidates, path.Join(dir, name))
					}
				}
			} else {
				candidates = []string{path.Join(dir, dataRootUnescape(comp))}
			}
			for _, c := range candidates {
				ops++
				if ops > dataRootGlobMaxOps {
					return true
				}
				info, err := fsys.lstat(c)
				if err != nil {
					return true
				}
				switch {
				case !info.Exists:
				case last:
					return true
				case info.Dir && !info.Symlink:
					next = append(next, c)
				}
			}
		}
		if len(next) == 0 {
			return false
		}
		dirs = next
	}
	return false
}

// dataRootDenyMatch is the deny test shared by every caller; beneath decides a root that sits
// above a wildcard entry, the one case the path alone cannot answer.
func dataRootDenyMatch(p string, extra []string, beneath func(p, pattern string) bool) bool {
	if len(dataRootComponents(path.Clean(p))) == 0 {
		return true
	}
	entries := append(append([]string{}, dataRootDenyList...), extra...)
	for _, d := range entries {
		if d == "" {
			continue
		}
		switch dataRootRelation(p, d) {
		case dataRootRelEqual, dataRootRelInside:
			return true
		case dataRootRelAbove:
			if !dataRootHasWildcard(d) || beneath(p, d) {
				return true
			}
		}
	}
	return false
}

// dataRootDenied is the deny test without the disk: a root above a wildcard entry is refused,
// since nothing can say whether a match sits beneath it.
func dataRootDenied(p string, extra []string) bool {
	return dataRootDenyMatch(p, extra, func(string, string) bool { return true })
}

// dataRootDeniedOn is the deny test against fsys: a root above a wildcard entry is refused only
// when something matching the entry exists beneath it (/mnt/tank with ix-applications, not /mnt/data).
func dataRootDeniedOn(fsys dataRootLinkReader, p string, extra []string) bool {
	return dataRootDenyMatch(p, extra, func(p, pattern string) bool {
		return dataRootPatternBeneath(fsys, p, pattern)
	})
}

// dataRootDeniedByName is the deny test before the disk is read: a root above a wildcard entry
// is left to dataRootDeniedOn on the resolved path.
func dataRootDeniedByName(p string, extra []string) bool {
	return dataRootDenyMatch(p, extra, func(string, string) bool { return false })
}

// dataRootUnder reports whether p is strictly inside base, both clean absolute paths.
func dataRootUnder(p, base string) bool {
	if base == "/" {
		return p != "/" && strings.HasPrefix(p, "/")
	}
	return strings.HasPrefix(p, base+"/")
}

// resolveDataRootPath resolves every symlink in p the way the kernel would, but through
// fsys, so an absolute link target stays inside the helper's /host. It returns a missing
// refusal when a component does not exist and symlink_in_path on a loop.
func resolveDataRootPath(fsys dataRootLinkReader, p string) (string, error) {
	queue := dataRootComponents(p)
	cur := "/"
	links := 0
	for len(queue) > 0 {
		comp := queue[0]
		queue = queue[1:]
		switch comp {
		case "", ".":
			continue
		case "..":
			cur = path.Dir(cur)
			continue
		}
		next := path.Join(cur, comp)
		info, err := fsys.lstat(next)
		if err != nil {
			return "", err
		}
		if !info.Exists {
			return "", &dataRootOpError{Code: dataRootCodeMissing, Msg: next}
		}
		if !info.Symlink {
			cur = next
			continue
		}
		links++
		if links > dataRootMaxSymlinks {
			return "", &dataRootOpError{Code: dataRootCodeSymlinkInPath, Msg: "too many links at " + next}
		}
		target, err := fsys.readlink(next)
		if err != nil {
			return "", err
		}
		if target == "" {
			return "", &dataRootOpError{Code: dataRootCodeSymlinkInPath, Msg: "empty link at " + next}
		}
		if strings.HasPrefix(target, "/") {
			cur = "/"
		}
		queue = append(strings.Split(target, "/"), queue...)
	}
	return cur, nil
}

// dataRootCoveringMount returns the mount whose point is the longest component prefix of p.
func dataRootCoveringMount(mounts []dataRootMount, p string) (dataRootMount, bool) {
	var best dataRootMount
	found := false
	for _, m := range mounts {
		if m.Point != p && !dataRootUnder(p, m.Point) {
			continue
		}
		if !found || len(m.Point) > len(best.Point) {
			best, found = m, true
		}
	}
	return best, found
}

// dataRootIdenticalBind reports whether m looks like `-v X:X`: the bind source within its
// filesystem must be a component suffix of the mount point. It cannot see where that
// filesystem is mounted on the host, so a same-named folder elsewhere still passes.
func dataRootIdenticalBind(m dataRootMount) bool {
	if m.Point == "/" {
		return false
	}
	if m.Root == "/" || m.Root == m.Point {
		return true
	}
	return strings.HasSuffix(m.Point, m.Root) && strings.HasPrefix(m.Root, "/")
}

// dataRootNetworkFS reports whether a filesystem type is remote or FUSE, where ownership
// and locking may not behave like a local disk.
func dataRootNetworkFS(fsType string) bool {
	switch fsType {
	case "nfs", "nfs4", "cifs", "smb", "smb2", "smb3", "smbfs", "9p", "ceph", "glusterfs", "fuse":
		return true
	}
	return strings.HasPrefix(fsType, "fuse.")
}

// dataRootOwnershipWarnings applies § 6.1 item 5 as warnings (CEO decision 3): the root and
// every ancestor root-owned and not world-writable. A sticky ancestor is safe, because
// nobody but root can rename the root-owned entry beneath it.
func dataRootOwnershipWarnings(fsys dataRootFS, resolved string) ([]Check, error) {
	var out []Check
	chain := []string{"/"}
	cur := "/"
	for _, c := range dataRootComponents(resolved) {
		cur = path.Join(cur, c)
		chain = append(chain, cur)
	}
	for i, p := range chain {
		info, err := fsys.lstat(p)
		if err != nil {
			return nil, err
		}
		worldWritable := info.Mode.Perm()&0o002 != 0
		if i == len(chain)-1 {
			if info.UID != 0 {
				out = append(out, Check{Code: dataRootCodeNotRootOwned, Detail: p})
			}
			if worldWritable {
				out = append(out, Check{Code: dataRootCodeWorldWritable, Detail: p})
			}
			continue
		}
		if info.UID != 0 || (worldWritable && info.Mode&fs.ModeSticky == 0) {
			out = append(out, Check{Code: dataRootCodeAncestorUnsafe, Detail: p})
		}
	}
	return out, nil
}

// validateDataRoot runs § 6.1 on raw. Errors refuse the root; warnings (ownership, network
// filesystems) are for the admin to acknowledge. A denied path is refused before the
// filesystem is touched, and every later check runs on the resolved path.
func validateDataRoot(fsys dataRootFS, opts dataRootValidateOptions, raw string) ValidateResult {
	res := ValidateResult{Errors: []Check{}, Warnings: []Check{}, InstallKind: opts.InstallKind}
	fail := func(c Check) ValidateResult {
		res.Errors = append(res.Errors, c)
		res.OK = false
		return res
	}
	cleaned, chk := normaliseDataRootPath(raw)
	if chk != nil {
		return fail(*chk)
	}
	deny := append(append([]string{}, opts.ExtraDeny...), dataRootDockerDeny(fsys, opts.DockerRoot)...)
	if dataRootDeniedByName(cleaned, deny) {
		return fail(Check{Code: dataRootCodeDeniedPath, Detail: cleaned})
	}
	resolved, err := resolveDataRootPath(fsys, cleaned)
	if err != nil {
		return fail(Check{Code: dataRootCodeOf(err), Detail: cleaned})
	}
	res.Resolved = resolved
	if dataRootDeniedOn(fsys, resolved, deny) {
		return fail(Check{Code: dataRootCodeDeniedPath, Detail: resolved})
	}
	info, err := fsys.lstat(resolved)
	if err != nil {
		return fail(Check{Code: dataRootCodeFailed})
	}
	if !info.Dir {
		return fail(Check{Code: dataRootCodeNotDirectory, Detail: resolved})
	}
	warnings, err := dataRootOwnershipWarnings(fsys, resolved)
	if err != nil {
		return fail(Check{Code: dataRootCodeFailed})
	}
	res.Warnings = append(res.Warnings, warnings...)
	if opts.NoWriteProbe {
		res.Warnings = append(res.Warnings, Check{Code: dataRootWarnWriteProbePending, Detail: resolved})
	} else if err := fsys.probeWrite(resolved); err != nil {
		res.Errors = append(res.Errors, Check{Code: dataRootCodeOf(err), Detail: resolved})
	}

	mounts, mountErr := fsys.mounts()
	covering, covered := dataRootCoveringMount(mounts, resolved)
	statType, free, err := fsys.statfs(resolved)
	if err == nil {
		res.FreeBytes = free
		res.FsType = statType
	}
	if covered && covering.FSType != "" {
		res.FsType = covering.FSType
	}
	if dataRootNetworkFS(res.FsType) {
		res.Warnings = append(res.Warnings, Check{Code: dataRootCodeNetworkFS, Detail: res.FsType})
	}
	if opts.InstallKind == InstallKindContainer && (mountErr != nil || !covered || !dataRootIdenticalBind(covering)) {
		res.Errors = append(res.Errors, Check{Code: dataRootCodeNotMounted, Detail: resolved})
	}
	res.OK = len(res.Errors) == 0
	return res
}

// parseDataRootMounts reads mountinfo text, keeping the bind root, mount point, type and
// source of each line; a malformed line is skipped.
func parseDataRootMounts(data string) []dataRootMount {
	var out []dataRootMount
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 6 || len(fields) < sep+2 {
			continue
		}
		m := dataRootMount{
			Root:   unescapeMountPath(fields[3]),
			Point:  unescapeMountPath(fields[4]),
			FSType: fields[sep+1],
		}
		if len(fields) > sep+2 {
			m.Source = unescapeMountPath(fields[sep+2])
		}
		out = append(out, m)
	}
	return out
}
