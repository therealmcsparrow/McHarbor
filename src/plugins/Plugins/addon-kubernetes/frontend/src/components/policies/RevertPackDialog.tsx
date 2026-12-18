// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Select } from '@resources/components/ui/Select';
import { useRevertPolicy } from '../../hooks/usePolicies';
import { KUBE_PERM } from '../../permissions';
import type { PolicyAssignment, RevertRequest } from '../../policy-types';

type Props = {
  namespace: string;
  assignments: PolicyAssignment[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

type Choice = { value: string; request: RevertRequest; label: string; description: string };

/**
 * Reverts one pack on a namespace: Pod Security labels go back to what they were before
 * McHarbor first touched them; a network pack deletes only its own labelled policies.
 */
export function RevertPackDialog({ namespace, assignments, open: isOpen, onOpenChange, onSuccess }: Props) {
  const { t } = useTranslation('kubernetes');
  const revert = useRevertPolicy();
  const choices: Choice[] = assignments.flatMap((a): Choice[] => {
    if (a.kind === 'pss') {
      const pack = t(`policies.packs.${a.pack}.name`);
      return [{
        value: 'pss',
        request: { namespace, kind: 'pss' },
        label: t('policies.revert.pss', { pack }),
        description: t('policies.revert.pssDescription'),
      }];
    }
    return (a.templates ?? []).map((tmpl) => {
      const pack = t(`policies.packs.${tmpl.pack}.name`);
      return {
        value: `netpol:${tmpl.pack}`,
        request: { namespace, kind: 'netpol', pack: tmpl.pack },
        label: pack,
        description: t('policies.revert.netpolDescription', { pack }),
      };
    });
  });
  const [picked, setPicked] = useState('');
  const choice = choices.find((c) => c.value === picked) ?? choices[0];
  if (!choice) return null;

  return (
    <MutationConfirmDialog
      open={isOpen}
      onOpenChange={onOpenChange}
      title={t('policies.revert.title', { namespace })}
      description={choice.description}
      confirmLabel={t('policies.revert.confirm')}
      variant="destructive"
      permission={KUBE_PERM.POLICY_MANAGE}
      mutation={revert}
      variables={choice.request}
      onSuccess={onSuccess}
    >
      {choices.length > 1 && (
        <div className="flex flex-col gap-2">
          <Label>{t('policies.revert.choose')}</Label>
          <Select
            ariaLabel={t('policies.revert.choose')}
            value={choice.value}
            onChange={setPicked}
            searchable={false}
            options={choices.map((c) => ({ value: c.value, label: c.label }))}
          />
        </div>
      )}
    </MutationConfirmDialog>
  );
}
