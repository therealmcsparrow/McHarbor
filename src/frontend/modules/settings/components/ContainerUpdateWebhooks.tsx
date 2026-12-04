// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconAdjustments, IconCopy, IconPlus, IconRefresh, IconTrash, IconWebhook } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { Select } from '@resources/components/ui/Select';
import { copyToClipboard } from '@resources/utils/clipboard';
import { timeAgo } from '@resources/utils/format';
import {
  UPDATE_WEBHOOK_KINDS,
  useCreateUpdateWebhook,
  useDeleteUpdateWebhook,
  useRotateUpdateWebhook,
  useUpdateWebhooks,
  type UpdateWebhook,
  type UpdateWebhookKind,
  type UpdateWebhookSecret,
} from '../hooks/useUpdateWebhooks';
import { UpdateWebhookRevealDialog, webhookDeliveryUrl } from './UpdateWebhookRevealDialog';
import { UpdateWebhookScopeDialog } from './UpdateWebhookScopeDialog';

// Registry webhooks make the schedule a fallback: a push or a pull queues a check for the containers using that image.
export function ContainerUpdateWebhooks() {
  const { t } = useTranslation('settings');
  const webhooks = useUpdateWebhooks();
  const create = useCreateUpdateWebhook();
  const rotate = useRotateUpdateWebhook();
  const remove = useDeleteUpdateWebhook();
  const [adding, setAdding] = useState(false);
  const [newName, setNewName] = useState('');
  const [kind, setKind] = useState<UpdateWebhookKind>('generic');
  const [revealed, setRevealed] = useState<UpdateWebhookSecret | null>(null);
  const [pendingRotate, setPendingRotate] = useState<UpdateWebhook | null>(null);
  const [pendingDelete, setPendingDelete] = useState<UpdateWebhook | null>(null);
  const [scoping, setScoping] = useState<UpdateWebhook | null>(null);

  // An empty list is unrestricted, not "none": allowsPolicy/allowsEnv in updates/webhook.go pass everything.
  const scopeLabel = (n: number) =>
    n === 0 ? t('updates.webhooks.scope.all') : t('updates.webhooks.scope.count', { count: n });

  const kindOptions = UPDATE_WEBHOOK_KINDS.map((k) => ({
    value: k,
    label: t(`updates.webhooks.kinds.${k}`),
  }));

  const submit = () => {
    if (!newName.trim()) return;
    create.mutate(
      { name: newName.trim(), kind },
      {
        onSuccess: (data) => {
          setRevealed(data);
          setAdding(false);
          setNewName('');
        },
      },
    );
  };

  const confirmRotate = () => {
    if (!pendingRotate) return;
    rotate.mutate(pendingRotate.id, {
      onSuccess: (data) => {
        setRevealed(data);
        setPendingRotate(null);
      },
    });
  };

  return (
    <section className="space-y-3" aria-labelledby="update-webhooks-title">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h3 id="update-webhooks-title" className="text-sm font-semibold text-foreground">
            {t('updates.webhooks.title')}
          </h3>
          <p className="text-sm text-muted-foreground">{t('updates.webhooks.description')}</p>
        </div>
        <Button permission={PERM.UPDATES_MANAGE} variant="outline" onClick={() => setAdding(true)}>
          <IconPlus className="size-4" />
          {t('updates.webhooks.add')}
        </Button>
      </div>

      {adding && (
        <div className="mc-glass space-y-3 rounded-lg p-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <Label className="mb-1.5">{t('updates.webhooks.nameLabel')}</Label>
              <Input
                value={newName}
                maxLength={100}
                placeholder={t('updates.webhooks.namePlaceholder')}
                onChange={(e) => setNewName(e.target.value)}
              />
            </div>
            <div>
              <Label className="mb-1.5">{t('updates.webhooks.kindLabel')}</Label>
              <Select
                value={kind}
                options={kindOptions}
                ariaLabel={t('updates.webhooks.kindLabel')}
                onChange={(v) => setKind(v as UpdateWebhookKind)}
              />
            </div>
          </div>
          <p className="text-xs text-muted-foreground">{t(`updates.webhooks.hint.${kind}`)}</p>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={() => setAdding(false)}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button permission={PERM.UPDATES_MANAGE} disabled={!newName.trim() || create.isPending} onClick={submit}>
              {t('updates.webhooks.create')}
            </Button>
          </div>
        </div>
      )}

      {webhooks.isError && <ErrorState error={webhooks.error} onRetry={() => void webhooks.refetch()} />}
      {webhooks.data?.length === 0 && !adding && (
        <p className="py-4 text-center text-sm text-muted-foreground">{t('updates.webhooks.empty')}</p>
      )}

      <div className="space-y-2">
        {webhooks.data?.map((hook) => (
          <div key={hook.id} className="mc-glass flex items-center justify-between gap-3 rounded-md px-3 py-2 text-sm">
            <div className="min-w-0 space-y-0.5">
              <span className="flex items-center gap-2 font-medium">
                <IconWebhook className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span className="truncate">{hook.name}</span>
                <Badge variant="secondary">{t(`updates.webhooks.kinds.${hook.kind}`)}</Badge>
              </span>
              <p className="truncate font-mono text-xs text-muted-foreground">{hook.path}</p>
              <p className="text-xs text-muted-foreground">
                {t('updates.webhooks.scope.summary', {
                  policies: scopeLabel(hook.policyIds.length),
                  environments: scopeLabel(hook.environmentIds.length),
                })}
              </p>
              <p className="text-xs text-muted-foreground">
                {hook.lastDeliveryAt
                  ? t('updates.webhooks.lastDelivery', {
                      when: timeAgo(hook.lastDeliveryAt),
                      status: hook.lastDeliveryStatus,
                    })
                  : t('updates.webhooks.neverDelivered')}
              </p>
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('updates.webhooks.copyUrlFor', { name: hook.name })}
                onClick={() => void copyToClipboard(webhookDeliveryUrl(hook))}
              >
                <IconCopy className="size-4" />
              </Button>
              <Button
                permission={PERM.UPDATES_MANAGE}
                variant="ghost"
                size="icon"
                aria-label={t('updates.webhooks.scope.edit', { name: hook.name })}
                onClick={() => setScoping(hook)}
              >
                <IconAdjustments className="size-4" />
              </Button>
              <Button
                permission={PERM.UPDATES_MANAGE}
                variant="ghost"
                size="icon"
                aria-label={t('updates.webhooks.rotateFor', { name: hook.name })}
                onClick={() => setPendingRotate(hook)}
              >
                <IconRefresh className="size-4" />
              </Button>
              <Button
                permission={PERM.UPDATES_MANAGE}
                variant="ghost"
                size="icon"
                aria-label={t('updates.webhooks.deleteFor', { name: hook.name })}
                onClick={() => setPendingDelete(hook)}
              >
                <IconTrash className="size-4" />
              </Button>
            </div>
          </div>
        ))}
      </div>

      <ConfirmDialog
        open={pendingRotate !== null}
        onOpenChange={(isOpen) => {
          if (isOpen) return;
          setPendingRotate(null);
          rotate.reset();
        }}
        variant="caution"
        permission={PERM.UPDATES_MANAGE}
        title={t('updates.webhooks.rotateTitle', { name: pendingRotate?.name ?? '' })}
        description={t('updates.webhooks.rotateDescription')}
        confirmLabel={t('updates.webhooks.rotate')}
        loading={rotate.isPending}
        onConfirm={confirmRotate}
      >
        {rotate.error && (
          <p
            role="alert"
            className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words whitespace-pre-wrap text-destructive"
          >
            {rotate.error.message}
          </p>
        )}
      </ConfirmDialog>

      <MutationConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPendingDelete(null);
        }}
        title={t('updates.webhooks.deleteTitle', { name: pendingDelete?.name ?? '' })}
        description={t('updates.webhooks.deleteDescription')}
        confirmLabel={t('actions.delete', { ns: 'common' })}
        permission={PERM.UPDATES_MANAGE}
        mutation={remove}
        variables={pendingDelete?.id ?? ''}
      />

      <UpdateWebhookRevealDialog webhook={revealed} onClose={() => setRevealed(null)} />
      <UpdateWebhookScopeDialog webhook={scoping} onClose={() => setScoping(null)} />
    </section>
  );
}
