// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/backupcrypto"
)

// TestArchiveIntegrityErrorsAreNotWrongKey checks that a cut or altered archive keeps its own
// code through the wrapping a restore adds, instead of being reported as a wrong key.
func TestArchiveIntegrityErrorsAreNotWrongKey(t *testing.T) {
	crypto, err := backupcrypto.NewFromKeyMaterial(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	var sealed bytes.Buffer
	w, _, err := crypto.EncryptWriter(&sealed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(bytes.Repeat([]byte("x"), 5000)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	full := sealed.Bytes()

	readAll := func(archive []byte) error {
		r, _, err := crypto.DecryptReader(bytes.NewReader(archive))
		if err != nil {
			return err
		}
		_, err = io.ReadAll(r)
		return fmt.Errorf("reading backup restore entry: %w", err)
	}

	truncated := readAll(full[:len(full)-3])
	if !isArchiveIntegrityError(truncated) || archiveIntegrityCode(truncated) != ErrBackupArchiveTruncated {
		t.Fatalf("truncated archive: %v", truncated)
	}
	altered := append([]byte(nil), full...)
	altered[len(altered)-1] ^= 1
	tampered := readAll(altered)
	if !isArchiveIntegrityError(tampered) || archiveIntegrityCode(tampered) != ErrBackupArchiveTampered {
		t.Fatalf("altered archive: %v", tampered)
	}
	if isArchiveIntegrityError(ErrBackupRestoreKeyInvalid) || isArchiveIntegrityError(errors.New("disk full")) {
		t.Fatal("an unrelated error was classified as an integrity failure")
	}
}
