// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrSealCredential means the credential given for a sealed export does not open the vault seal it was
// made under; it never says which part was wrong.
var ErrSealCredential = errors.New("the credential does not open the vault seal this export was made under")

// SealRecord is the vault seal a sealed export carries: the seal_config row and every seal_envelopes row,
// column name to text. It holds the export's master key only in wrapped form.
type SealRecord struct {
	Config    map[string]string
	Envelopes []map[string]string
}

// SealOpener turns a seal record into the master key it wraps, and the master before it when values may
// still be sealed with that one. The keys are used in memory only, for this one restore.
type SealOpener func(SealRecord) (master, previous []byte, err error)

// add reads the current table entry into the record.
func (s *SealRecord) add(a *Artifact, e Entry) error {
	for {
		row, err := a.Row()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		cells := make(map[string]string, len(row))
		for i, c := range e.Columns {
			switch v := row[i].(type) {
			case nil:
			case string:
				cells[strings.ToLower(c)] = v
			case []byte:
				cells[strings.ToLower(c)] = string(v)
			default:
				cells[strings.ToLower(c)] = fmt.Sprint(v)
			}
		}
		if strings.EqualFold(e.Name, "seal_config") {
			s.Config = cells
			continue
		}
		s.Envelopes = append(s.Envelopes, cells)
	}
}

// open runs opener and puts the export's master key where an unsealed export carries it. Every failure
// reads as ErrSealCredential, since the file itself already opened and was checked.
func (s *SealRecord) open(opener SealOpener, blobs Blobs) (previous []byte, err error) {
	master, previous, err := opener(*s)
	if err != nil {
		return nil, &ArtifactError{Err: fmt.Errorf("%w: %w", ErrSealCredential, err)}
	}
	blobs[KeyEncryption] = master
	return previous, nil
}
