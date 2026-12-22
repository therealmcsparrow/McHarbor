// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { ruleRow, type RuleRow } from '../hooks/useWorkloadPolicyForm';

const MAX_RULES = 16;

type WorkloadClaimRulesFieldProps = {
  rules: RuleRow[];
  onChange: (rules: RuleRow[]) => void;
  incomplete: boolean;
};

/** The claim rules of a trust policy: every row must match the token for the policy to accept it. */
export function WorkloadClaimRulesField({ rules, onChange, incomplete }: WorkloadClaimRulesFieldProps) {
  const { t } = useTranslation('security');
  const update = (rowId: string, patch: Partial<RuleRow>) =>
    onChange(rules.map((rule) => (rule.rowId === rowId ? { ...rule, ...patch } : rule)));

  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium">{t('workloadIdentity.form.rules')}</legend>
      <p className="text-xs text-muted-foreground">{t('workloadIdentity.form.rulesHint')}</p>
      {rules.map((rule) => (
        <div key={rule.rowId} className="flex items-center gap-2">
          <div className="w-44 shrink-0">
            <Label className="sr-only" htmlFor={`${rule.rowId}-claim`}>
              {t('workloadIdentity.form.claim')}
            </Label>
            <Input
              id={`${rule.rowId}-claim`}
              value={rule.claim}
              onChange={(e) => update(rule.rowId, { claim: e.target.value })}
              placeholder={t('workloadIdentity.form.claimPlaceholder')}
              className="font-mono"
            />
          </div>
          <div className="min-w-0 flex-1">
            <Label className="sr-only" htmlFor={`${rule.rowId}-pattern`}>
              {t('workloadIdentity.form.pattern')}
            </Label>
            <Input
              id={`${rule.rowId}-pattern`}
              value={rule.pattern}
              onChange={(e) => update(rule.rowId, { pattern: e.target.value })}
              placeholder={t('workloadIdentity.form.patternPlaceholder')}
              className="font-mono"
            />
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('workloadIdentity.form.removeRule')}
            disabled={rules.length === 1}
            onClick={() => onChange(rules.filter((r) => r.rowId !== rule.rowId))}
          >
            <IconTrash className="size-3.5 text-muted-foreground" />
          </Button>
        </div>
      ))}
      {incomplete && <p className="text-xs text-warning">{t('workloadIdentity.form.rulesIncomplete')}</p>}
      <Button
        variant="ghost"
        size="sm"
        disabled={rules.length >= MAX_RULES}
        onClick={() => onChange([...rules, ruleRow({ claim: '', pattern: '' })])}
      >
        <IconPlus className="mr-1 size-3.5" />
        {t('workloadIdentity.form.addRule')}
      </Button>
    </fieldset>
  );
}
