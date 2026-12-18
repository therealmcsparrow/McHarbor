// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';

/**
 * Translates a value the server names (a state, a reason), and shows the raw value when this build has
 * no word for it. One function per group keeps the group name out of the JSX.
 */
export function useEncryptionLabels() {
  const { t, i18n } = useTranslation('encryption');
  const pick = (group: string, value: string): string => {
    const key = `${group}.${value}`;
    return i18n.exists(key, { ns: 'encryption' }) ? t(key) : value;
  };
  return {
    source: (value: string) => pick('source', value),
    ringReason: (value: string) => pick('ringReason', value),
    keyKind: (value: string) => pick('keys.kind', value),
    keyState: (value: string) => pick('keys.state', value),
    runStatus: (value: string) => pick('run.status', value),
    runReason: (value: string) => pick('run.reason', value),
    previousReason: (value: string) => pick('previous.reason', value),
  };
}
