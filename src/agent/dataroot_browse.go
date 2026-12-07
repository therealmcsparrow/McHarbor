// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"path"
	"slices"
	"strings"
)

// dataRootBrowseMaxEntries bounds the names one browse reads, so a folder holding a million
// entries answers with the first ones and Truncated instead of a reply too large for the transport.
const dataRootBrowseMaxEntries = 500

// browse lists the sub-folders of p through the same host view validate uses: symlinks resolve
// inside it, nothing is opened for writing, and only folder names leave the host.
func (s *dataRootState) browse(ctx context.Context, raw string) (BrowseResult, error) {
	p, bad := normaliseDataRootPath(raw)
	if bad != nil {
		return BrowseResult{}, &dataRootOpError{Code: bad.Code, Msg: bad.Detail}
	}
	fsys, err := s.newFS(s.hostRoot)
	if err != nil {
		return BrowseResult{}, err
	}
	return browseDataRootDir(ctx, fsys, p, s.installKind == InstallKindContainer)
}

// browseDataRootDir is browse against an arbitrary filesystem, so tests drive it with a fake.
func browseDataRootDir(ctx context.Context, fsys dataRootLinkReader, p string, containerView bool) (BrowseResult, error) {
	resolved, err := resolveDataRootPath(fsys, p)
	if err != nil {
		return BrowseResult{}, err
	}
	info, err := fsys.lstat(resolved)
	if err != nil {
		return BrowseResult{}, err
	}
	if !info.Dir {
		return BrowseResult{}, &dataRootOpError{Code: dataRootCodeNotDirectory, Msg: resolved}
	}
	names, err := dataRootListDir(fsys, resolved, dataRootBrowseMaxEntries)
	if err != nil {
		return BrowseResult{}, err
	}
	out := BrowseResult{Path: resolved, Entries: []BrowseEntry{}, ContainerView: containerView}
	if resolved != "/" {
		out.Parent = path.Dir(resolved)
	}
	if len(names) > dataRootBrowseMaxEntries {
		names = names[:dataRootBrowseMaxEntries]
		out.Truncated = true
	}
	for _, name := range names {
		if ctx.Err() != nil {
			return BrowseResult{}, ctx.Err()
		}
		if entry, ok := browseEntry(fsys, path.Join(resolved, name), name); ok {
			out.Entries = append(out.Entries, entry)
		}
	}
	slices.SortFunc(out.Entries, func(a, b BrowseEntry) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// browseEntry keeps a folder, and a symlink whose target resolves to a folder inside the host
// view; a dangling link or one that cannot be read is left out rather than failing the listing.
func browseEntry(fsys dataRootLinkReader, full, name string) (BrowseEntry, bool) {
	info, err := fsys.lstat(full)
	if err != nil || !info.Exists {
		return BrowseEntry{}, false
	}
	if info.Dir {
		return BrowseEntry{Name: name}, true
	}
	if !info.Symlink {
		return BrowseEntry{}, false
	}
	target, err := resolveDataRootPath(fsys, full)
	if err != nil {
		return BrowseEntry{}, false
	}
	tinfo, err := fsys.lstat(target)
	if err != nil || !tinfo.Dir {
		return BrowseEntry{}, false
	}
	return BrowseEntry{Name: name, Link: true}, true
}
