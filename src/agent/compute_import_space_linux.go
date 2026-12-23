// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
	"github.com/therealmcsparrow/mcharbor-agent/compute/vm"
)

// importRoots lists every folder an import may be staged in: the compute root's own, and one inside
// each registered pool that is a path. A pool is often on the big disk while the compute root is not.
func (rt *computeRuntime) importRoots() []string {
	roots := []string{filepath.Join(computeRoot, importStagingDir)}
	if rt.poolRegistry != nil {
		for _, target := range rt.poolRegistry.pathTargets() {
			roots = append(roots, filepath.Join(target, storage.StagingDirName))
		}
	}
	return roots
}

// pickImportRoot returns the root whose disk has the most room. The first root wins a tie and is the
// answer when nothing can be measured.
func pickImportRoot(roots []string, free func(dir string) (int64, error)) string {
	best, bestFree := roots[0], int64(-1)
	for _, root := range roots {
		room, err := free(filepath.Dir(root))
		if err != nil {
			continue
		}
		if room > bestFree {
			best, bestFree = root, room
		}
	}
	return best
}

// freeBytes is the room a process can use on the disk that holds dir.
func freeBytes(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("compute: statfs %s: %w", dir, err)
	}
	return int64(st.Bavail) * int64(st.Bsize), nil //nolint:unconvert // Statfs_t field widths vary by arch
}

// stagedDisk is the compute root or pool a staged file <root>/<folder>/<import>/<file> is in, which is
// the name an operator knows.
func stagedDisk(file string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

// requireRoom refuses a write that cannot fit, naming the folder, so nobody frees space on the
// wrong disk. A disk that cannot be measured is not a reason to refuse.
func requireRoom(dir string, need int64, free func(dir string) (int64, error)) error {
	if need <= 0 {
		return nil
	}
	if room, err := free(dir); err == nil && room < need {
		return fmt.Errorf("compute: this import needs %s on the disk that holds %s, and only %s is free there",
			vm.HumanBytes(need), dir, vm.HumanBytes(room))
	}
	return nil
}

// explainFullDisk names the disk when a write failed because it is full; any other error is unchanged.
func explainFullDisk(dir string, err error) error {
	if !errors.Is(err, unix.ENOSPC) && !errors.Is(err, unix.EDQUOT) {
		return err
	}
	return fmt.Errorf("compute: the disk that holds %s is full", dir)
}

// convertedSize is the least room the converted disks take: what each source really holds, or its
// full size when the source does not say.
func convertedSize(disks []VMImportDisk) int64 {
	var total int64
	for _, disk := range disks {
		size := disk.VirtualSize
		if disk.ActualSize > 0 && disk.ActualSize < size {
			size = disk.ActualSize
		}
		total += size
	}
	return total
}

// removeImport deletes an import's staged files from every root, and a pool's staging folder once it
// is empty, so nothing McHarbor made stays behind in a pool.
func (rt *computeRuntime) removeImport(importID string) error {
	var errs []error
	for i, root := range rt.importRoots() {
		if err := os.RemoveAll(filepath.Join(root, filepath.Base(importID))); err != nil {
			errs = append(errs, err)
			continue
		}
		if i == 0 {
			continue
		}
		if err := os.Remove(root); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, unix.ENOTEMPTY) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
