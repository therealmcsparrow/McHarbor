// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package lxc

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// paxRecord encodes one PAX extended-header record, whose length counts itself.
func paxRecord(key, value string) string {
	body := " " + key + "=" + value + "\n"
	length := len(body) + 1
	for len(fmt.Sprint(length))+len(body) != length {
		length = len(fmt.Sprint(length)) + len(body)
	}
	return fmt.Sprintf("%d%s", length, body)
}

// rawHeader builds a 512-byte ustar header by hand, because archive/tar refuses to
// write the GNU.sparse records this test needs.
func rawHeader(name string, typeflag byte, size int) []byte {
	block := make([]byte, 512)
	copy(block[0:], name)
	copy(block[100:], "0000644\x00")
	copy(block[108:], "0000000\x00")
	copy(block[116:], "0000000\x00")
	copy(block[124:], fmt.Sprintf("%011o\x00", size))
	copy(block[136:], "00000000000\x00")
	for i := 148; i < 156; i++ {
		block[i] = ' '
	}
	block[156] = typeflag
	copy(block[257:], "ustar\x0000")
	sum := 0
	for _, b := range block {
		sum += int(b)
	}
	copy(block[148:], fmt.Sprintf("%06o\x00 ", sum))
	return block
}

func padded(data string) []byte {
	out := make([]byte, (len(data)+511)/512*512)
	copy(out, data)
	return out
}

// sparseArchive is a PAX 1.0 sparse member that claims 64 MiB from a kilobyte of
// archive; small enough that an extractor lacking the guard cannot fill a disk.
func sparseArchive() []byte {
	pax := paxRecord("GNU.sparse.major", "1") + paxRecord("GNU.sparse.minor", "0") +
		paxRecord("GNU.sparse.name", "big") + paxRecord("GNU.sparse.realsize", "67108864")
	data := "1\n0\n4\n"
	var out bytes.Buffer
	out.Write(rawHeader("PaxHeaders/big", 'x', len(pax)))
	out.Write(padded(pax))
	out.Write(rawHeader("big", '0', 512+4))
	out.Write(padded(data))
	out.Write(padded("abcd"))
	out.Write(make([]byte, 1024))
	return out.Bytes()
}

func TestRefuseSparseCatchesACraftedPAXSparseMember(t *testing.T) {
	reader := tar.NewReader(bytes.NewReader(sparseArchive()))
	header, err := reader.Next()
	if err != nil {
		t.Fatalf("the crafted archive must parse so the guard sees what extraction would: %v", err)
	}
	if err := refuseSparse(header); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("refuseSparse = %v, header %+v", err, header)
	}
}

func TestRefuseSparseLetsOrdinaryMembersThrough(t *testing.T) {
	for _, header := range []*tar.Header{
		{Name: "etc/hosts", Typeflag: tar.TypeReg, Size: 10},
		{Name: "bin/", Typeflag: tar.TypeDir},
		{Name: "x", Typeflag: tar.TypeReg, PAXRecords: map[string]string{"SCHILY.xattr.user.k": "v", "path": "x"}},
	} {
		if err := refuseSparse(header); err != nil {
			t.Errorf("%+v: %v", header, err)
		}
	}
	if err := refuseSparse(&tar.Header{Name: "s", Typeflag: tar.TypeGNUSparse}); !errors.Is(err, ErrUnsafeArchive) {
		t.Errorf("an old GNU sparse member is refused: %v", err)
	}
}

func TestLayerGuardChargesDeclaredSizeBeforeCopying(t *testing.T) {
	left := int64(100)
	guard := newLayerGuard(func() int64 { return left })
	if err := guard.admit(&tar.Header{Name: "fits", Typeflag: tar.TypeReg, Size: 100}); err != nil {
		t.Fatalf("a file exactly the budget is fine: %v", err)
	}
	err := guard.admit(&tar.Header{Name: "huge", Typeflag: tar.TypeReg, Size: 101})
	if !errors.Is(err, ErrUnsafeArchive) || !strings.Contains(err.Error(), "huge") {
		t.Fatalf("a file declaring more than is left must be refused up front: %v", err)
	}
	if err := guard.admit(&tar.Header{Name: "dir/", Typeflag: tar.TypeDir, Size: 9999}); err != nil {
		t.Errorf("only regular files are charged: %v", err)
	}
}

func TestLayerGuardCapsTheMembersPerLayer(t *testing.T) {
	guard := &layerGuard{limit: 3, remaining: func() int64 { return 1 << 40 }}
	for i := 0; i < 3; i++ {
		if err := guard.admit(&tar.Header{Name: fmt.Sprintf("f%d", i), Typeflag: tar.TypeReg}); err != nil {
			t.Fatalf("member %d: %v", i, err)
		}
	}
	if err := guard.admit(&tar.Header{Name: "one-too-many", Typeflag: tar.TypeReg}); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("the member over the cap must fail cleanly: %v", err)
	}
	if maxLayerMembers != 1_000_000 {
		t.Errorf("the production cap is %d", maxLayerMembers)
	}
}
