// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import type { AvailabilitySubjectType } from './useAvailability';

/** Names a subject type: the host's own from this namespace, a plugin's from the one it declared. */
export function useSubjectTypeLabel(types: AvailabilitySubjectType[] | undefined): (type: string) => string {
  const { t, i18n } = useTranslation('availability');
  return (type) => {
    const declared = types?.find((x) => x.type === type);
    if (!declared) return type;
    const ns = declared.labelNs || 'availability';
    return i18n.exists(declared.labelKey, { ns }) ? t(declared.labelKey, { ns }) : type;
  };
}
