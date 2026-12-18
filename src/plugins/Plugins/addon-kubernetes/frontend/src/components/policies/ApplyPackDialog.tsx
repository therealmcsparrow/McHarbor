// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { usePolicyPacks, usePolicyPreview } from '../../hooks/usePolicies';
import { KUBE_PERM } from '../../permissions';
import type { PolicyPreview } from '../../policy-types';
import { ApplyPackConfirmDialog } from './ApplyPackConfirmDialog';

type Props = {
  namespace: string;
  onClose: () => void;
};

const LABEL_KEY = 'namespaceLabelKey';
const LABEL_VALUE = 'namespaceLabelValue';

/** Picks a pack, runs the server-side dry run, then hands the result to the confirm. */
export function ApplyPackDialog({ namespace, onClose }: Props) {
  const { t } = useTranslation('kubernetes');
  const packs = usePolicyPacks();
  const preview = usePolicyPreview();
  const [pack, setPack] = useState('');
  const [labelKey, setLabelKey] = useState('');
  const [labelValue, setLabelValue] = useState('');
  const [shown, setShown] = useState<PolicyPreview | null>(null);
  const keyId = useId();
  const valueId = useId();

  const chosen = packs.data?.find((p) => p.key === pack) ?? packs.data?.find((p) => p.recommended);
  const needsParams = Boolean(chosen && chosen.params.length > 0);
  const params = needsParams ? { [LABEL_KEY]: labelKey.trim(), [LABEL_VALUE]: labelValue.trim() } : undefined;

  if (shown) {
    return (
      <ApplyPackConfirmDialog
        preview={shown}
        params={params}
        open
        onOpenChange={(nextOpen) => {
          if (!nextOpen) onClose();
        }}
      />
    );
  }

  return (
    <Dialog open onOpenChange={(nextOpen) => !nextOpen && onClose()}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('policies.apply.title', { namespace })}</DialogTitle>
          <DialogDescription>{t('policies.apply.description')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="flex flex-col gap-4">
          {packs.error && <ErrorState variant="inline" title={t('policies.errors.packsFailed')} error={packs.error} />}
          {packs.data && chosen && (
            <div className="flex flex-col gap-2">
              <Label>{t('policies.apply.pack')}</Label>
              <Select
                ariaLabel={t('policies.apply.pack')}
                value={chosen.key}
                onChange={(value) => setPack(value)}
                searchable={false}
                options={packs.data.map((p) => ({ value: p.key, label: t(`policies.packs.${p.key}.name`) }))}
              />
              <p className="text-sm text-muted-foreground">
                {chosen.recommended && <Badge variant="success" className="mr-2">{t('policies.apply.recommended')}</Badge>}
                {t(`policies.packs.${chosen.key}.description`)}
              </p>
            </div>
          )}
          {needsParams && (
            <div className="grid grid-cols-2 gap-3">
              <div className="flex flex-col gap-1">
                <Label htmlFor={keyId}>{t('policies.apply.labelKey')}</Label>
                <Input id={keyId} value={labelKey} onChange={(evt) => setLabelKey(evt.target.value)} />
              </div>
              <div className="flex flex-col gap-1">
                <Label htmlFor={valueId}>{t('policies.apply.labelValue')}</Label>
                <Input id={valueId} value={labelValue} onChange={(evt) => setLabelValue(evt.target.value)} />
              </div>
            </div>
          )}
          {preview.isError && (
            <p role="alert" className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words text-destructive">
              {preview.error.message}
            </p>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('policies.apply.cancel')}
          </Button>
          <Button
            permission={KUBE_PERM.POLICY_MANAGE}
            disabled={preview.isPending || !chosen || (needsParams && (!labelKey.trim() || !labelValue.trim()))}
            onClick={() => {
              if (!chosen) return;
              preview.mutate({ namespace, pack: chosen.key, ...(params ? { params } : {}) }, { onSuccess: setShown });
            }}
          >
            {t('policies.apply.preview')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
