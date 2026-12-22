// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const checkInfo = "mcharbor/seal-check/v1"

// MasterCheck returns hex(HMAC-SHA256(HKDF(master, "mcharbor/seal-check/v1"), sealID)), stored in
// seal_config so a master that arrives by handover or a share quorum is confirmed without a trial
// unwrap of the ring. It reveals nothing usable about master.
func MasterCheck(master []byte, sealID string) (string, error) {
	mac, err := masterCheck(master, sealID)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(mac), nil
}

func masterCheck(master []byte, sealID string) ([]byte, error) {
	if len(master) != keyLength || !validID(sealID) {
		return nil, ErrMalformedEnvelope
	}
	k, err := hkdf.Key(sha256.New, master, nil, checkInfo, keyLength)
	if err != nil {
		return nil, fmt.Errorf("unseal: deriving check key: %w", err)
	}
	defer clear(k)
	h := hmac.New(sha256.New, k)
	h.Write([]byte(sealID))
	return h.Sum(nil), nil
}

// VerifyMasterCheck reports, in constant time, whether master matches the stored check for sealID.
func VerifyMasterCheck(master []byte, sealID, check string) bool {
	want, err := hex.DecodeString(check)
	if err != nil {
		return false
	}
	got, err := masterCheck(master, sealID)
	if err != nil {
		return false
	}
	return hmac.Equal(got, want)
}
