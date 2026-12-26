// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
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
import { FormField } from '@resources/components/ui/FormField';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { ALLOWANCE_FIGURES, minutesText, type AllowanceFigure } from '@resources/utils/allowance';
import { useSaveSlaTarget, type SlaTarget } from '@resources/hooks/useSla';

const WINDOW_MINUTES = 30 * 24 * 60;

type SlaTargetDialogProps = {
  /** The stored row, or an empty one for a subject without a target of its own. */
  target: SlaTarget;
  title: string;
  exists: boolean;
  onClose: () => void;
};

export function SlaTargetDialog({ target, title, exists, onClose }: SlaTargetDialogProps) {
  const { t } = useTranslation('availability');
  const save = useSaveSlaTarget();
  const [draft, setDraft] = useState<Record<AllowanceFigure, number | null>>({
    uptime: target.uptimeTarget,
    availability: target.availabilityTarget,
  });
  const empty = draft.uptime === null && draft.availability === null;

  const field = (figure: AllowanceFigure, value: number | null) => (
    <FormField
      key={figure}
      label={t(`allowance.${figure}`, { ns: 'common' })}
      htmlFor={`sla-${figure}`}
      description={t(`allowance.${figure}Hint`, { ns: 'common' })}
    >
      <NumberInput
        id={`sla-${figure}`}
        nullable
        value={value}
        onChange={(next) => setDraft((d) => ({ ...d, [figure]: next }))}
        min={0.001}
        max={100}
        step={0.1}
        suffix="%"
      />
      <p className="text-xs text-foreground" aria-live="polite">
        {value === null
          ? t('sla.leaveEmpty')
          : t('sla.allows', { time: minutesText(t, (WINDOW_MINUTES * (100 - value)) / 100) })}
      </p>
    </FormField>
  );

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{t('sla.dialogDescription')}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-5">
          <div className="grid items-start gap-5 sm:grid-cols-2">
            {ALLOWANCE_FIGURES.map((figure) => field(figure, draft[figure]))}
          </div>
          {save.isError && (
            <p
              role="alert"
              className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
            >
              {save.error.message}
            </p>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            variant={empty && exists ? 'destructive' : 'default'}
            permission={PERM.AVAILABILITY_MANAGE}
            permissionEnvironmentId={target.environmentId}
            disabled={save.isPending || (empty && !exists)}
            onClick={() =>
              save.mutate(
                { ...target, uptimeTarget: draft.uptime, availabilityTarget: draft.availability },
                { onSuccess: onClose },
              )
            }
          >
            {empty && exists ? t('sla.remove') : t('actions.save', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
