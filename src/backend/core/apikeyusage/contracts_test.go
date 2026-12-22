// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeyusage

import "testing"

// TestOutcomeValidKnowsIPDenied guards the recorder: an outcome Valid rejects is stored as
// accepted, which would turn an IP refusal into a success in the usage history.
func TestOutcomeValidKnowsIPDenied(t *testing.T) {
	for _, o := range []Outcome{OutcomeAccepted, OutcomeRevoked, OutcomeExpired, OutcomeOwnerInvalid, OutcomeIPDenied, OutcomeSignatureInvalid} {
		if !o.Valid() {
			t.Errorf("%q must be valid", o)
		}
	}
	if OutcomeIPDenied != "ip_denied" {
		t.Fatalf("OutcomeIPDenied = %q; the stored value and the UI filter read ip_denied", OutcomeIPDenied)
	}
	if OutcomeSignatureInvalid != "signature_invalid" {
		t.Fatalf("OutcomeSignatureInvalid = %q; the stored value and the UI filter read signature_invalid", OutcomeSignatureInvalid)
	}
	if Outcome("bogus").Valid() {
		t.Fatal("an unknown outcome must not be valid")
	}
}
