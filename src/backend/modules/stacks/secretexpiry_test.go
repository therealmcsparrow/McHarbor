// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestDeploySecretErrorNamesAnExpiredBlockedSecret: a deploy refused because a secret expired under
// a blocking policy tells the operator which secret, through the coded message.
func TestDeploySecretErrorNamesAnExpiredBlockedSecret(t *testing.T) {
	err := fmt.Errorf("resolving: %w", &secrets.SecretExpiredError{Name: "DB_ROOT"})
	msg := deploySecretError(context.Background(), err)
	if !strings.Contains(msg, "DB_ROOT") || !strings.Contains(msg, "expired") || msg == "resolving stack secrets failed" {
		t.Fatalf("deploy message = %q, want the coded expiry message naming DB_ROOT", msg)
	}
	if got := deploySecretError(context.Background(), context.DeadlineExceeded); got != composeSecretError(context.DeadlineExceeded) {
		t.Fatalf("other errors changed: %q", got)
	}
}
