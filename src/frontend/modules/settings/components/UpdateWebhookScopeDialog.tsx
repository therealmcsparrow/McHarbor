// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Label } from '@resources/components/ui/Label';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { useSetUpdateWebhookScope, type UpdateWebhook } from '../hooks/useUpdateWebhooks';
import { useUpdatePolicies } from '../hooks/useUpdates';

type Props = {
  webhook: UpdateWebhook | null;
  onClose: () => void;
};

type ScopeListProps = {
  legend: string;
  empty: string;
  items: { id: string; name: string }[];
  selected: string[];
  onToggle: (id: string) => void;
};

function ScopeList({ legend, empty, items, selected, onToggle }: ScopeListProps) {
  return (
    <fieldset className="space-y-2">
      <legend className="mb-1 text-sm font-medium text-foreground">{legend}</legend>
      {items.length === 0 && <p className="text-xs text-muted-foreground">{empty}</p>}
      <div className="max-h-40 space-y-1 overflow-y-auto">
        {items.map((item) => (
          <Label key={item.id} className="flex items-center gap-2 text-sm font-normal">
            <Checkbox checked={selected.includes(item.id)} onCheckedChange={() => onToggle(item.id)} />
            <span className="truncate">{item.name}</span>
          </Label>
        ))}
      </div>
    </fieldset>
  );
}

function ScopeForm({ webhook, onClose }: { webhook: UpdateWebhook; onClose: () => void }) {
  const { t } = useTranslation('settings');
  const policies = useUpdatePolicies();
  const environments = useEnvironmentList();
  const save = useSetUpdateWebhookScope();
  const [policyIds, setPolicyIds] = useState(webhook.policyIds);
  const [environmentIds, setEnvironmentIds] = useState(webhook.environmentIds);

  const toggle = (list: string[], set: (next: string[]) => void) => (id: string) =>
    set(list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);

  return (
    <>
      <div className="space-y-4">
        <ScopeList
          legend={t('updates.webhooks.scope.policies')}
          empty={t('updates.webhooks.scope.noPolicies')}
          items={(policies.data ?? []).map((p) => ({ id: p.id, name: p.name }))}
          selected={policyIds}
          onToggle={toggle(policyIds, setPolicyIds)}
        />
        <ScopeList
          legend={t('updates.webhooks.scope.environments')}
          empty={t('updates.webhooks.scope.noEnvironments')}
          items={(environments.data ?? []).map((e) => ({ id: e.id, name: e.name }))}
          selected={environmentIds}
          onToggle={toggle(environmentIds, setEnvironmentIds)}
        />
        {save.error && (
          <p role="alert" className="text-xs break-words whitespace-pre-wrap text-destructive">
            {save.error.message}
          </p>
        )}
      </div>
      <DialogFooter>
        <Button variant="ghost" onClick={onClose}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          permission={PERM.UPDATES_MANAGE}
          disabled={save.isPending}
          onClick={() => save.mutate({ id: webhook.id, policyIds, environmentIds }, { onSuccess: onClose })}
        >
          {t('updates.webhooks.scope.save')}
        </Button>
      </DialogFooter>
    </>
  );
}

/** Edits which policies and environments one webhook may check; an empty list lifts the limit on that axis. */
export function UpdateWebhookScopeDialog({ webhook, onClose }: Props) {
  const { t } = useTranslation('settings');
  return (
    <Dialog open={webhook !== null} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('updates.webhooks.scope.title', { name: webhook?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('updates.webhooks.scope.description')}</DialogDescription>
        </DialogHeader>
        {webhook && <ScopeForm key={webhook.id} webhook={webhook} onClose={onClose} />}
      </DialogContent>
    </Dialog>
  );
}
