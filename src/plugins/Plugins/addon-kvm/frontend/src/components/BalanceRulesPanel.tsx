// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPencil, IconPlus, IconTrash } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { BALANCE_PERM } from '../permissions';
import { useDeleteBalanceRule, useBalanceRules, useSaveBalanceRule } from '../hooks/useBalancing';
import type { BalanceGroup, BalanceRule, BalanceRuleKind } from '../types-balance';

const KINDS: BalanceRuleKind[] = ['anti_affinity', 'affinity'];

function RuleDialog({
  group,
  rule,
  machines,
  onClose,
}: {
  group: BalanceGroup;
  rule?: BalanceRule;
  machines: { id: string; name: string }[];
  onClose: () => void;
}) {
  const { t } = useTranslation('vm');
  const save = useSaveBalanceRule();
  const [ruleName, setRuleName] = useState(rule?.name ?? '');
  const [kind, setKind] = useState<BalanceRuleKind>(rule?.kind ?? 'anti_affinity');
  const [vmIds, setVmIds] = useState<string[]>(rule?.vmIds ?? []);

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{rule ? t('balancing.rules.editTitle') : t('balancing.rules.createTitle')}</DialogTitle>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-1.5">
            <Label htmlFor="balance-rule-name">{t('balancing.rules.name')}</Label>
            <Input id="balance-rule-name" value={ruleName} onChange={(evt) => setRuleName(evt.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label>{t('balancing.rules.kind')}</Label>
            <Select
              value={kind}
              ariaLabel={t('balancing.rules.kind')}
              options={KINDS.map((value) => ({ value, label: t(`balancing.rules.kinds.${value}`) }))}
              onChange={(value) => setKind(value as BalanceRuleKind)}
            />
            <p className="text-xs text-muted-foreground">{t(`balancing.rules.kindHelp.${kind}`)}</p>
          </div>
          <div className="grid gap-1.5">
            <Label>{t('balancing.rules.machines')}</Label>
            <MultiSelect
              value={vmIds}
              onChange={setVmIds}
              ariaLabel={t('balancing.rules.machines')}
              placeholder={t('balancing.rules.machinesPlaceholder')}
              options={machines.map((machine) => ({ value: machine.id, label: machine.name }))}
            />
          </div>
          {save.isError && <Alert variant="destructive" description={save.error.message} />}
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t('actions.cancel', { ns: 'common' })}
          </Button>
          <Button
            permission={BALANCE_PERM.MANAGE}
            disabled={!ruleName.trim() || vmIds.length < 2 || save.isPending}
            onClick={() =>
              save.mutate(
                { groupId: group.id, ruleId: rule?.id, body: { name: ruleName, kind, vmIds } },
                { onSuccess: onClose },
              )
            }
          >
            {t('actions.save', { ns: 'common' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Placement rules of one group: guests that must share a host, or must not. */
export function BalanceRulesPanel({
  group,
  machines,
}: {
  group: BalanceGroup;
  machines: { id: string; name: string }[];
}) {
  const { t } = useTranslation('vm');
  const rules = useBalanceRules(group.id);
  const remove = useDeleteBalanceRule();
  const [editing, setEditing] = useState<BalanceRule | 'new' | null>(null);
  const [deleting, setDeleting] = useState<BalanceRule | null>(null);

  if (rules.isLoading) return <Spinner />;
  if (rules.isError) return <ErrorState error={rules.error} onRetry={() => void rules.refetch()} />;

  return (
    <div className="space-y-4 p-5">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">{t('balancing.rules.body')}</p>
        <Button permission={BALANCE_PERM.MANAGE} onClick={() => setEditing('new')}>
          <IconPlus className="mr-1.5 h-4 w-4" aria-hidden="true" />
          {t('balancing.rules.add')}
        </Button>
      </div>

      {(rules.data ?? []).length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('balancing.rules.empty')}</p>
      ) : (
        <ul className="divide-y divide-border border border-border">
          {(rules.data ?? []).map((rule) => (
            <li key={rule.id} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
              <span>
                <span className="font-medium">{rule.name}</span>{' '}
                <Badge variant={rule.kind === 'affinity' ? 'info' : 'warning'}>
                  {t(`balancing.rules.kinds.${rule.kind}`)}
                </Badge>{' '}
                <span className="text-muted-foreground">
                  {t('balancing.rules.count', { count: rule.vmIds.length })}
                </span>
              </span>
              <span className="flex gap-1">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t('balancing.rules.edit')}
                  permission={BALANCE_PERM.MANAGE}
                  onClick={() => setEditing(rule)}
                >
                  <IconPencil className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t('balancing.rules.delete')}
                  permission={BALANCE_PERM.MANAGE}
                  onClick={() => {
                    remove.reset();
                    setDeleting(rule);
                  }}
                >
                  <IconTrash className="h-4 w-4" aria-hidden="true" />
                </Button>
              </span>
            </li>
          ))}
        </ul>
      )}

      {editing && (
        <RuleDialog
          group={group}
          rule={editing === 'new' ? undefined : editing}
          machines={machines}
          onClose={() => setEditing(null)}
        />
      )}

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(isOpen) => !isOpen && setDeleting(null)}
        title={t('balancing.rules.deleteTitle', { name: deleting?.name ?? '' })}
        description={t('balancing.rules.deleteBody')}
        confirmLabel={t('balancing.rules.delete')}
        permission={BALANCE_PERM.MANAGE}
        loading={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate({ groupId: group.id, ruleId: deleting.id }, { onSuccess: () => setDeleting(null) })
        }
      >
        {remove.isError && <Alert variant="destructive" description={remove.error.message} />}
      </ConfirmDialog>
    </div>
  );
}
