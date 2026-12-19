// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import type { WafExclusion } from '../types';

/** Names an exclusion the way the table, the dialogs and the audit log describe it. */
export function useExclusionLabel() {
  const { t } = useTranslation('ingress');
  return (e: Pick<WafExclusion, 'kind' | 'ruleId' | 'targetKind' | 'targetName'>) =>
    e.kind === 'target' && e.targetKind
      ? t('waf.exclusion.target', {
          rule: e.ruleId,
          kind: t(`waf.exclusion.kind.${e.targetKind}`),
          name: e.targetName,
        })
      : t('waf.exclusion.rule', { rule: e.ruleId });
}
