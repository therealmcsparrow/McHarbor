// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { PERM } from '@core/auth/permissionKeys';
import type { UpdatePolicy } from '../hooks/useUpdates';
import { PolicySafetyFields, type PolicySafety } from './PolicySafetyFields';

type Props = {
  policy: UpdatePolicy;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  saving: boolean;
  onSave: (value: PolicySafety) => Promise<unknown>;
};

function SafetyForm({
  policy,
  saving,
  onSave,
  onCancel,
}: Omit<Props, 'open' | 'onOpenChange'> & { onCancel: () => void }) {
  const { t } = useTranslation('settings');
  const [draft, setDraft] = useState<PolicySafety>({
    minImageAgeHours: policy.minImageAgeHours,
    scanGate: policy.scanGate,
    rollbackOnUnhealthy: policy.rollbackOnUnhealthy,
    healthTimeoutSeconds: policy.healthTimeoutSeconds,
    settleSeconds: policy.settleSeconds,
  });
  return (
    <>
      <PolicySafetyFields value={draft} onChange={setDraft} />
      <DialogFooter>
        <Button variant="outline" onClick={onCancel}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={PERM.UPDATES_MANAGE} disabled={saving} onClick={() => void onSave(draft)}>
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </>
  );
}

// The form mounts only while open, so every opening starts from the stored policy.
export function PolicySafetyDialog({ policy, open: isOpen, onOpenChange, saving, onSave }: Props) {
  const { t } = useTranslation('settings');
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('updates.safety.dialogTitle', { name: policy.name })}</DialogTitle>
          <DialogDescription>{t('updates.safety.dialogDescription')}</DialogDescription>
        </DialogHeader>
        {isOpen && <SafetyForm policy={policy} saving={saving} onSave={onSave} onCancel={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  );
}
