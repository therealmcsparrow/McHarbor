// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"fmt"
	"strings"
)

// ErrReferenceNotFound means the secret has no reference with that id.
var ErrReferenceNotFound = fmt.Errorf("%w: reference", ErrNotFound)

// UnlinkReference clears the credential link one reference row records, so the field it names
// stops resolving the secret and the row holds no credential until one is set again. A reference
// that is not a credential link (a stack or container using the secret by name) is refused with
// ErrNotLinkable: it is removed by editing that resource, never from here.
func (s *Service) UnlinkReference(ctx context.Context, secretID, referenceID string) (SecretReference, error) {
	refs, err := referencesOf(ctx, s.db, secretID)
	if err != nil {
		return SecretReference{}, err
	}
	for _, ref := range refs {
		if ref.ID != referenceID {
			continue
		}
		table, isLink := strings.CutPrefix(ref.ResourceType, linkResourcePrefix)
		if !isLink || ref.Field == nil {
			return ref, fmt.Errorf("%w: %s", ErrNotLinkable, ref.ResourceType)
		}
		target := LinkTarget{Table: table, RowID: ref.ResourceID, Field: *ref.Field}
		if ref.ResourceName != nil {
			target.RowName = *ref.ResourceName
		}
		if err := s.Unlink(ctx, target); err != nil {
			return ref, err
		}
		return ref, nil
	}
	return SecretReference{}, ErrReferenceNotFound
}
