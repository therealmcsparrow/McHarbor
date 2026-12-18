// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// bbolt on-disk constants the validator reads (go.etcd.io/bbolt internal/common). bbolt writes
// native byte order; every platform McHarbor ships on is little-endian.
const (
	boltMagic          = 0xED0CDAED
	boltPageHeader     = 16
	boltBranchElem     = 16
	boltLeafElem       = 16
	boltBranchFlag     = 0x01
	boltLeafFlag       = 0x02
	boltBucketLeafFlag = 0x01
	boltBucketHeader   = 16
	boltMaxDepth       = 64
	boltMinPageSize    = 512
	boltMaxPageSize    = 64 << 10
)

// boltFile reads pages of a bbolt file through ReadAt, so a hostile page can never make the
// reader touch memory outside the file.
type boltFile struct {
	r        io.ReaderAt
	size     int64
	pageSize int64
	hwm      uint64
	visited  map[uint64]bool
	// budget is the work left: one unit per page and per element, inline buckets included, so
	// overlapping inline buckets cannot make the walk exponential.
	budget int
}

// boltWorkBudget bounds one tree walk; a 512 MiB store of 4 KiB pages has about 131k pages.
const boltWorkBudget = 4_000_000

// spend takes n units of work and fails once the budget is gone.
func (b *boltFile) spend(n int) error {
	b.budget -= n
	if b.budget < 0 {
		return corrupt("the store takes more work to check than any real Portainer database")
	}
	return nil
}

// validateBoltFile walks every tree reachable from the root bucket before bbolt itself is
// allowed to: each page id must lie below the high-water mark and inside the file, no page may
// be reached twice (a cycle), page types and element bounds must hold, and depth is capped.
// Anything else is ErrDatabaseCorrupt. It is a first filter that turns most hostile files into a
// clean refusal; the safety net is that it and bbolt only ever run in the child process.
func validateBoltFile(path string) error {
	f, err := os.Open(path) //nolint:gosec // the importer's own temp file
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDatabaseCorrupt, err)
	}
	defer func() { closeutil.Report(f.Close(), "portainer database check") }()
	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDatabaseCorrupt, err)
	}
	pageSize, err := boltPageSize(f, st.Size(), int64(os.Getpagesize()))
	if err != nil {
		return err
	}
	metas, err := boltMetas(f, pageSize)
	if err != nil {
		return err
	}
	// bbolt prefers the valid meta with the higher transaction id and falls back to the other,
	// so the tree of every valid meta is walked, each against its own high-water mark.
	for _, m := range metas {
		b := &boltFile{r: f, size: st.Size(), pageSize: pageSize, hwm: m.hwm, visited: map[uint64]bool{}, budget: boltWorkBudget}
		if b.hwm == 0 || int64(b.hwm) > b.size/b.pageSize+1 {
			return corrupt("high-water mark %d beyond the file", b.hwm)
		}
		if err := b.walk(m.root, 0); err != nil {
			return err
		}
	}
	return nil
}

func corrupt(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrDatabaseCorrupt}, args...)...)
}

// boltMeta is one valid meta page's root bucket page and high-water mark.
type boltMeta struct {
	root, hwm uint64
}

// boltVersion and boltMetaSumBytes are bbolt's common.Version and the bytes its meta checksum
// covers: everything before the checksum field (magic … txid).
const (
	boltVersion      = 2
	boltMetaSumBytes = 56
	boltProbeBuffer  = 0x1000
	boltProbeSteps   = 14
)

// boltMetaValid is bbolt's Meta.Validate on a buffer that starts with a page header: magic,
// version, and the FNV-64a checksum of the fields before it.
func boltMetaValid(buf []byte) bool {
	if len(buf) < boltPageHeader+boltMetaSumBytes+8 {
		return false
	}
	m := buf[boltPageHeader:]
	if binary.LittleEndian.Uint32(m[0:]) != boltMagic || binary.LittleEndian.Uint32(m[4:]) != boltVersion {
		return false
	}
	h := fnv.New64a()
	h.Write(m[:boltMetaSumBytes]) //nolint:errcheck,gosec // hash.Hash.Write never returns an error
	return binary.LittleEndian.Uint64(m[boltMetaSumBytes:]) == h.Sum64()
}

// boltPageSize is bbolt v1.5.1's DB.getPageSize: the page size a valid meta 0 states; else the
// page size stated by the first valid meta found probing 1 KiB, 2 KiB, … 16 MiB; else, when
// either probe could read a page, the OS page size (what bbolt's DB.pageSize defaults to on a
// read-only open without Options.PageSize). It never compares a meta's stated size with its offset.
func boltPageSize(r io.ReaderAt, size, osPageSize int64) (int64, error) {
	var canRead0, canRead1 bool
	buf := make([]byte, boltProbeBuffer)
	if n, err := r.ReadAt(buf, 0); err == nil && n == len(buf) {
		canRead0 = true
		if boltMetaValid(buf) {
			return checkedPageSize(int64(binary.LittleEndian.Uint32(buf[boltPageHeader+8:])))
		}
	}
	for i := 0; i <= boltProbeSteps; i++ {
		pos := int64(1024) << uint(i)
		if pos >= size-1024 {
			break
		}
		probe := make([]byte, boltProbeBuffer)
		n, err := r.ReadAt(probe, pos)
		if (err == nil && n == len(probe)) || (errors.Is(err, io.EOF) && int64(n) == size-pos) {
			canRead1 = true
			if boltMetaValid(probe) {
				return checkedPageSize(int64(binary.LittleEndian.Uint32(probe[boltPageHeader+8:])))
			}
		}
	}
	if canRead0 || canRead1 {
		return checkedPageSize(osPageSize)
	}
	return 0, corrupt("no readable meta page")
}

// checkedPageSize refuses a page size this check will not walk; a real Portainer store uses the
// OS page size, so refusing an odd one costs nothing.
func checkedPageSize(ps int64) (int64, error) {
	if ps < boltMinPageSize || ps > boltMaxPageSize {
		return 0, corrupt("page size %d", ps)
	}
	return ps, nil
}

// boltMetas reads meta 0 and meta 1 at the page size bbolt will use and returns the valid ones.
// bbolt opens the store when at least one validates and prefers the higher transaction id, so
// both are returned and walked; with neither valid, bbolt itself refuses the file.
func boltMetas(r io.ReaderAt, pageSize int64) ([]boltMeta, error) {
	var out []boltMeta
	for _, off := range []int64{0, pageSize} {
		buf := make([]byte, boltPageHeader+boltMetaSumBytes+8)
		if _, err := r.ReadAt(buf, off); err != nil || !boltMetaValid(buf) {
			continue
		}
		m := buf[boltPageHeader:]
		out = append(out, boltMeta{root: binary.LittleEndian.Uint64(m[16:]), hwm: binary.LittleEndian.Uint64(m[40:])})
	}
	if len(out) == 0 {
		return nil, corrupt("no valid meta page")
	}
	return out, nil
}

// readPage returns the bytes of page id including its overflow pages.
func (b *boltFile) readPage(id uint64) ([]byte, error) {
	if id < 2 || id >= b.hwm {
		return nil, corrupt("page %d out of range (high-water mark %d)", id, b.hwm)
	}
	hdr := make([]byte, boltPageHeader)
	if _, err := b.r.ReadAt(hdr, int64(id)*b.pageSize); err != nil {
		return nil, corrupt("page %d unreadable", id)
	}
	overflow := uint64(binary.LittleEndian.Uint32(hdr[12:]))
	if id+overflow >= b.hwm {
		return nil, corrupt("page %d overflows past the high-water mark", id)
	}
	for i := uint64(0); i <= overflow; i++ {
		if b.visited[id+i] {
			return nil, corrupt("page %d reached twice", id+i)
		}
		b.visited[id+i] = true
	}
	buf := make([]byte, int64(overflow+1)*b.pageSize)
	if _, err := b.r.ReadAt(buf, int64(id)*b.pageSize); err != nil {
		return nil, corrupt("page %d unreadable", id)
	}
	return buf, nil
}

// walk validates the tree rooted at page id.
func (b *boltFile) walk(id uint64, depth int) error {
	if depth > boltMaxDepth {
		return corrupt("tree deeper than %d", boltMaxDepth)
	}
	page, err := b.readPage(id)
	if err != nil {
		return err
	}
	return b.walkBytes(page, depth)
}

// walkBytes validates one page held in memory: a page read from the file or an inline bucket.
func (b *boltFile) walkBytes(page []byte, depth int) error {
	if len(page) < boltPageHeader {
		return corrupt("short page")
	}
	flags := binary.LittleEndian.Uint16(page[8:])
	count := int(binary.LittleEndian.Uint16(page[10:]))
	if err := b.spend(1 + count); err != nil {
		return err
	}
	switch flags {
	case boltBranchFlag:
		if boltPageHeader+count*boltBranchElem > len(page) {
			return corrupt("branch elements past the page")
		}
		for i := 0; i < count; i++ {
			at := boltPageHeader + i*boltBranchElem
			e := page[at:]
			// bbolt reads the separator key at element address + pos, so it must lie in the page.
			pos, ksize := int(binary.LittleEndian.Uint32(e[0:])), int(binary.LittleEndian.Uint32(e[4:]))
			if start := at + pos; pos < 0 || ksize < 0 || start < 0 || start+ksize > len(page) || start+ksize < start {
				return corrupt("branch key past the page")
			}
			if err := b.walk(binary.LittleEndian.Uint64(e[8:]), depth+1); err != nil {
				return err
			}
		}
		return nil
	case boltLeafFlag:
		if boltPageHeader+count*boltLeafElem > len(page) {
			return corrupt("leaf elements past the page")
		}
		for i := 0; i < count; i++ {
			at := boltPageHeader + i*boltLeafElem
			e := page[at:]
			eflags := binary.LittleEndian.Uint32(e[0:])
			pos, ksize, vsize := int(binary.LittleEndian.Uint32(e[4:])), int(binary.LittleEndian.Uint32(e[8:])), int(binary.LittleEndian.Uint32(e[12:]))
			start := at + pos
			if pos < 0 || ksize < 0 || vsize < 0 || start < 0 || start+ksize+vsize > len(page) || start+ksize+vsize < start {
				return corrupt("leaf element past the page")
			}
			if eflags&boltBucketLeafFlag == 0 {
				continue
			}
			value := page[start+ksize : start+ksize+vsize]
			if len(value) < boltBucketHeader {
				return corrupt("short bucket header")
			}
			if root := binary.LittleEndian.Uint64(value); root != 0 {
				if err := b.walk(root, depth+1); err != nil {
					return err
				}
				continue
			}
			if depth+1 > boltMaxDepth {
				return corrupt("inline buckets nested too deep")
			}
			if err := b.walkBytes(value[boltBucketHeader:], depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return corrupt("page type %#x", flags)
}
