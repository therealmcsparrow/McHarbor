// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconTrash } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { useLocaleFormat } from '@resources/hooks/useLocaleFormat';
import {
  useCreateMaintenanceWindow,
  useDeleteMaintenanceWindow,
  useMaintenanceWindows,
  type MaintenanceWindow,
  type WindowInput,
} from '@resources/hooks/useMaintenance';
import { formatDate } from '@resources/utils/format';
import { describeCron } from '@resources/utils/schedule';

const EMPTY: WindowInput = {
  name: '',
  cron: '0 3 * * 0',
  durationMinutes: 60,
  reason: '',
  enabled: true,
  drain: false,
};

type CreateWindowDialogProps = { envId: string; open: boolean; onOpenChange: (isOpen: boolean) => void };

function CreateWindowDialog(props: CreateWindowDialogProps) {
  return props.open ? <CreateWindowForm {...props} /> : null;
}

function CreateWindowForm({ envId, onOpenChange }: CreateWindowDialogProps) {
  const { t } = useTranslation('environments');
  const baseId = useId();
  const mutation = useCreateMaintenanceWindow(envId);
  const [draft, setDraft] = useState<WindowInput>(EMPTY);
  const gate = usePermissionGate(PERM.ENVIRONMENTS_MAINTENANCE);

  return (
    <MutationConfirmDialog
      open
      onOpenChange={onOpenChange}
      title={t('maintenance.windows.createTitle')}
      description={t('maintenance.windows.createDescription')}
      confirmLabel={t('maintenance.windows.save')}
      variant="default"
      permission={PERM.ENVIRONMENTS_MAINTENANCE}
      mutation={mutation}
      variables={{ ...draft, name: draft.name.trim(), reason: draft.reason.trim() }}
      disabled={draft.name.trim() === '' || draft.cron.trim() === ''}
    >
      <div className="space-y-3">
        <div className="space-y-1">
          <Label htmlFor={`${baseId}-name`}>{t('maintenance.windows.name')}</Label>
          <Input
            id={`${baseId}-name`}
            value={draft.name}
            onChange={(evt) => setDraft({ ...draft, name: evt.target.value })}
          />
        </div>
        <ReadableScheduleField
          value={draft.cron}
          label={t('maintenance.windows.cron')}
          hint={t('maintenance.windows.cronHint')}
          onChange={(cron) => setDraft((current) => ({ ...current, cron }))}
        />
        <div className="space-y-1">
          <Label htmlFor={`${baseId}-length`}>{t('maintenance.windows.length')}</Label>
          <NumberInput
            id={`${baseId}-length`}
            min={1}
            max={10080}
            value={draft.durationMinutes}
            onChange={(durationMinutes) => setDraft({ ...draft, durationMinutes })}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor={`${baseId}-reason`}>{t('maintenance.field.reason')}</Label>
          <Input
            id={`${baseId}-reason`}
            value={draft.reason}
            maxLength={500}
            onChange={(evt) => setDraft({ ...draft, reason: evt.target.value })}
          />
        </div>
        <div className="flex items-start gap-2">
          <Checkbox
            id={`${baseId}-drain`}
            checked={draft.drain}
            disabled={gate.denied}
            title={gate.denied ? gate.reason : undefined}
            onCheckedChange={(checked) => setDraft((current) => ({ ...current, drain: checked === true }))}
          />
          <div className="space-y-0.5">
            <Label htmlFor={`${baseId}-drain`}>{t('maintenance.windows.drain')}</Label>
            <p className="text-xs text-muted-foreground">{t('maintenance.windows.drainHint')}</p>
          </div>
        </div>
      </div>
    </MutationConfirmDialog>
  );
}

export function DeleteWindowDialog({
  envId,
  target,
  onClose,
}: {
  envId: string;
  target: MaintenanceWindow | null;
  onClose: () => void;
}) {
  const { t } = useTranslation('environments');
  const mutation = useDeleteMaintenanceWindow(envId);
  return (
    <MutationConfirmDialog
      open={target !== null}
      onOpenChange={(isOpen) => !isOpen && onClose()}
      title={t('maintenance.windows.deleteTitle', { name: target?.name ?? '' })}
      description={t('maintenance.windows.deleteDescription')}
      confirmLabel={t('maintenance.windows.delete')}
      variant="destructive"
      permission={PERM.ENVIRONMENTS_MAINTENANCE}
      mutation={mutation}
      variables={target?.id ?? ''}
    />
  );
}

/** Scheduled windows of one environment: when each opens, how long it lasts and when it next runs. */
export function MaintenanceWindows({ envId }: { envId: string }) {
  const { t } = useTranslation('environments');
  const { t: tc } = useTranslation('common');
  const formatPrefs = useLocaleFormat();
  const windows = useMaintenanceWindows(envId);
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<MaintenanceWindow | null>(null);

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <h4 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          {t('maintenance.windows.title')}
        </h4>
        <Button
          size="sm"
          variant="outline"
          permission={PERM.ENVIRONMENTS_MAINTENANCE}
          onClick={() => setCreating(true)}
        >
          {t('maintenance.windows.add')}
        </Button>
      </div>
      {windows.isError && (
        <p role="alert" className="text-xs text-destructive">
          {windows.error.message}
        </p>
      )}
      {windows.data?.length === 0 && <p className="text-sm text-muted-foreground">{t('maintenance.windows.empty')}</p>}
      <ul className="space-y-2">
        {windows.data?.map((win) => (
          <li key={win.id} className="flex items-start justify-between gap-3 rounded-md border border-border p-3">
            <div className="min-w-0 text-sm">
              <p className="font-medium text-foreground">
                {win.name} {!win.enabled && <Badge variant="secondary">{t('maintenance.windows.disabled')}</Badge>}{' '}
                {win.drain && <Badge variant="outline">{t('maintenance.windows.drains')}</Badge>}
              </p>
              <p className="text-xs text-muted-foreground">
                {describeCron(win.cron, tc)}
                <span className="ml-2 font-mono opacity-70">{win.cron}</span>
                {' · '}
                {t('maintenance.windows.lasts', { minutes: win.durationMinutes })}
              </p>
              {win.nextRunAt && (
                <p className="text-xs text-muted-foreground">
                  {t('maintenance.windows.next', { when: formatDate(win.nextRunAt, formatPrefs) })}
                </p>
              )}
            </div>
            <Button
              size="icon"
              variant="ghost"
              aria-label={t('maintenance.windows.deleteLabel', { name: win.name })}
              permission={PERM.ENVIRONMENTS_MAINTENANCE}
              onClick={() => setDeleting(win)}
            >
              <IconTrash className="size-4" aria-hidden="true" />
            </Button>
          </li>
        ))}
      </ul>
      <CreateWindowDialog envId={envId} open={creating} onOpenChange={setCreating} />
      <DeleteWindowDialog envId={envId} target={deleting} onClose={() => setDeleting(null)} />
    </div>
  );
}
