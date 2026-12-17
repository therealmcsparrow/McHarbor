// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { DialogFooter } from '@resources/components/ui/Dialog';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import {
  DEFAULT_OLDER_THAN_DAYS,
  useSaveImageCleanupSchedule,
  type CleanupSchedule,
} from '@resources/hooks/useImageCleanup';
import { PERM } from '@core/auth/permissionKeys';
import { DEFAULT_PRUNE_FIELDS, PruneOptionsFields, toPruneOptions, type PruneFieldValues } from './PruneOptionsFields';

const DEFAULT_CRON = '0 3 * * 0';

type ImageCleanupScheduleFormProps = {
  schedule: CleanupSchedule | null;
  onCancel: () => void;
  onDelete: () => void;
  onSaved: () => void;
};

function initialFields(schedule: CleanupSchedule | null): PruneFieldValues {
  if (!schedule) return { ...DEFAULT_PRUNE_FIELDS, olderThanDays: DEFAULT_OLDER_THAN_DAYS };
  return {
    olderThanDays: schedule.olderThanDays,
    keepLabelsText: schedule.keepLabels.join(', '),
    danglingOnly: schedule.danglingOnly,
  };
}

/** Edits one environment's cleanup schedule; mounted fresh per dialog opening so it starts from what is saved. */
export function ImageCleanupScheduleForm({ schedule, onCancel, onDelete, onSaved }: ImageCleanupScheduleFormProps) {
  const { t } = useTranslation('images');
  const save = useSaveImageCleanupSchedule();
  const [enabled, setEnabled] = useState(schedule?.enabled ?? true);
  const [cron, setCron] = useState(schedule?.cron ?? DEFAULT_CRON);
  const [fields, setFields] = useState<PruneFieldValues>(() => initialFields(schedule));

  function submit() {
    save.mutate({ enabled, cron, ...toPruneOptions(fields) }, { onSuccess: onSaved });
  }

  return (
    <>
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-background p-3">
          <Label htmlFor="image-cleanup-enabled">{t('cleanup.enabled')}</Label>
          <Switch id="image-cleanup-enabled" checked={enabled} onCheckedChange={setEnabled} />
        </div>
        <ReadableScheduleField
          value={cron}
          onChange={setCron}
          label={t('cleanup.scheduleLabel')}
          hint={t('cleanup.scheduleHint')}
        />
        <PruneOptionsFields value={fields} onChange={(patch) => setFields((current) => ({ ...current, ...patch }))} />
        {save.isError && (
          <p
            role="alert"
            className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
          >
            {save.error.message}
          </p>
        )}
      </div>
      <DialogFooter>
        {schedule && (
          <Button variant="destructive" permission={PERM.IMAGES_MANAGE} onClick={onDelete} className="sm:mr-auto">
            {t('cleanup.delete.button')}
          </Button>
        )}
        <Button variant="outline" onClick={onCancel}>
          {t('cleanup.cancel')}
        </Button>
        <Button permission={PERM.IMAGES_MANAGE} disabled={save.isPending} onClick={submit}>
          {t('cleanup.save')}
        </Button>
      </DialogFooter>
    </>
  );
}
