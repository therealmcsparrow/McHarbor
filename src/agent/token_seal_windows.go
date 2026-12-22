// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// hostDPAPI binds to Windows data protection in the scope of the current account: another user of the
// machine cannot open the blob, whatever the file's access list says. The entropy ties it to this purpose.
func hostDPAPI() *dpapiFuncs {
	const quiet = windows.CRYPTPROTECT_UI_FORBIDDEN // a service has no desktop to ask on
	entropy := []byte(tokenSealAAD)
	return &dpapiFuncs{
		protect: func(in []byte) ([]byte, error) {
			if len(in) == 0 {
				return nil, errors.New("nothing to protect")
			}
			var out windows.DataBlob
			if err := windows.CryptProtectData(dataBlob(in), nil, dataBlob(entropy), 0, nil, quiet, &out); err != nil {
				return nil, err
			}
			return takeBlob(&out)
		},
		unprotect: func(in []byte) ([]byte, error) {
			if len(in) == 0 {
				return nil, errors.New("nothing to open")
			}
			var out windows.DataBlob
			if err := windows.CryptUnprotectData(dataBlob(in), nil, dataBlob(entropy), 0, nil, quiet, &out); err != nil {
				return nil, err
			}
			return takeBlob(&out)
		},
	}
}

func dataBlob(b []byte) *windows.DataBlob {
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]} //nolint:gosec // G115: a token-sized buffer
}

// takeBlob copies what Windows allocated, clears it and frees it.
func takeBlob(b *windows.DataBlob) ([]byte, error) {
	if b.Data == nil {
		return nil, errors.New("windows data protection returned nothing")
	}
	raw := unsafe.Slice(b.Data, b.Size)
	out := append([]byte(nil), raw...)
	clear(raw)
	_, err := windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return out, err
}

// ownedByMe is never consulted on Windows: tokenHost.checkPerms is false there, because the seal's
// protection is data protection (hostDPAPI), not the file's access list.
func ownedByMe(fs.FileInfo) bool { return false }

// openNoFollow opens path for reading, refusing a symlink or other non-regular entry found by
// Lstat first; Windows has no O_NOFOLLOW.
func openNoFollow(path string) (*os.File, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.Open(path)
}
