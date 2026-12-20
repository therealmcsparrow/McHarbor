// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Input } from '@resources/components/ui/Input';
import type { EnvImportIssue, EnvImportMode, EnvImportPreview, EnvImportRow } from '@resources/hooks/useStacks';
import { needsDecision, nameInvalid, offeredToVault, type VaultChoice, type VaultChoices } from './envImportDraft';

const MODES: readonly EnvImportMode[] = ['merge', 'replace'];
const MODE_LABEL = { merge: 'envImport.modeMerge', replace: 'envImport.modeReplace' } as const;
const MODE_HINT = { merge: 'envImport.modeMergeHint', replace: 'envImport.modeReplaceHint' } as const;
const STATUS_VARIANT = { new: 'success', changed: 'warning', unchanged: 'secondary' } as const;

type IssueListProps = { issues: EnvImportIssue[]; total: number; variant: 'destructive' | 'warning'; title: string };

function IssueList({ issues, total, variant, title }: IssueListProps) {
  const { t } = useTranslation('stacks');
  if (issues.length === 0) return null;
  return (
    <Alert variant={variant} title={title}>
      <ul className="list-disc pl-4 text-xs">
        {issues.map((issue) => (
          <li key={`${issue.line}-${issue.code}-${issue.key ?? ''}`}>
            {t('envImport.issueLine', {
              line: issue.line,
              message: t(`envImport.issues.${issue.code}`, { key: issue.key ?? '' }),
            })}
          </li>
        ))}
        {total > issues.length && (
          <li className="list-none">{t('envImport.moreIssues', { count: total - issues.length })}</li>
        )}
      </ul>
    </Alert>
  );
}

type RowProps = {
  row: EnvImportRow;
  choice: VaultChoice;
  vaultAllowed: boolean;
  onChange: (next: VaultChoice) => void;
};

function ReviewRow({ row, choice, vaultAllowed, onChange }: RowProps) {
  const { t } = useTranslation('stacks');
  const canVault = vaultAllowed && !row.reference && !row.empty;
  const shown = row.masked ? t('envImport.hiddenValue') : row.value === '' ? t('envImport.emptyValue') : row.value;
  const invalid = nameInvalid(choice);
  const undecided = needsDecision(row, choice);
  return (
    <tr className="border-b border-border align-top last:border-0">
      <td className="px-3 py-2 font-mono text-xs">{row.key}</td>
      <td className="px-3 py-2">
        <Badge variant={STATUS_VARIANT[row.status]}>{t(`envImport.status.${row.status}`)}</Badge>
      </td>
      <td className="max-w-[16rem] truncate px-3 py-2 font-mono text-xs text-muted-foreground">{shown}</td>
      <td className="px-3 py-2">
        <Checkbox
          aria-label={t('envImport.vaultToggle', { key: row.key })}
          checked={choice.on}
          disabled={!canVault}
          onCheckedChange={(next) => onChange({ ...choice, on: next === true })}
        />
      </td>
      <td className="px-3 py-2">
        {choice.on && (
          <div className="space-y-1">
            <Input
              variant="outline"
              aria-label={t('envImport.vaultName', { key: row.key })}
              aria-invalid={invalid || undecided}
              value={choice.name}
              onChange={(evt) =>
                onChange({ ...choice, name: evt.target.value.toUpperCase(), link: false, acceptDifferent: false })
              }
            />
            {invalid && <p className="text-xs text-destructive">{t('envImport.vaultNameInvalid')}</p>}
            {row.vaultExists && choice.name === row.suggestedName && (
              <div className="space-y-1 text-xs">
                <p className="text-muted-foreground">{t('envImport.vaultExists', { name: choice.name })}</p>
                {row.vaultExistsLinkable && (
                  <label className="flex items-center gap-2">
                    <Checkbox
                      aria-label={t('envImport.linkExisting', { name: choice.name })}
                      checked={choice.link}
                      onCheckedChange={(next) => onChange({ ...choice, link: next === true, acceptDifferent: false })}
                    />
                    <span>{t('envImport.linkExisting', { name: choice.name })}</span>
                  </label>
                )}
                {choice.link && (
                  <label className="flex items-center gap-2">
                    <Checkbox
                      aria-label={t('envImport.acceptDifferentAria', { key: row.key })}
                      checked={choice.acceptDifferent === true}
                      onCheckedChange={(next) => onChange({ ...choice, acceptDifferent: next === true })}
                    />
                    <span>{t('envImport.acceptDifferent')}</span>
                  </label>
                )}
                {undecided && <p className="text-warning">{t('envImport.renameToContinue')}</p>}
              </div>
            )}
          </div>
        )}
      </td>
    </tr>
  );
}

type EnvImportReviewProps = {
  preview: EnvImportPreview;
  choices: VaultChoices;
  onChoices: (next: VaultChoices) => void;
  mode: EnvImportMode;
  /** Omitted where there is nothing to merge into, such as a stack an import is about to create. */
  onMode?: (mode: EnvImportMode) => void;
};

/** The preview a person approves: the parsed rows, the merge or replace choice, and which rows go to the vault. */
export function EnvImportReview({ preview, choices, onChoices, mode, onMode }: EnvImportReviewProps) {
  const { t } = useTranslation('stacks');
  const offered = preview.rows.some(offeredToVault);
  return (
    <div className="space-y-3">
      <IssueList
        issues={preview.errors}
        total={preview.errorsTotal}
        variant="destructive"
        title={t('envImport.errorsTitle')}
      />
      <IssueList
        issues={preview.warnings}
        total={preview.warningsTotal}
        variant="warning"
        title={t('envImport.warningsTitle')}
      />

      {onMode && (
        <fieldset className="flex flex-wrap gap-2 border-0 p-0">
          <legend className="sr-only">{t('envImport.modeLabel')}</legend>
          {MODES.map((value) => (
            <Button
              key={value}
              size="sm"
              variant={mode === value ? 'default' : 'outline'}
              aria-pressed={mode === value}
              onClick={() => onMode(value)}
            >
              {t(MODE_LABEL[value])}
            </Button>
          ))}
          <p className="self-center text-xs text-muted-foreground">{t(MODE_HINT[mode])}</p>
        </fieldset>
      )}

      {!preview.vaultAllowed && offered && <Alert variant="info" description={t('envImport.vaultDenied')} />}

      <div className="max-h-[40vh] overflow-auto rounded-lg border border-border">
        <table className="w-full text-sm">
          <thead className="bg-muted/50">
            <tr className="border-b border-border text-left text-muted-foreground">
              <th className="px-3 py-2 font-medium">{t('envImport.columns.key')}</th>
              <th className="px-3 py-2 font-medium">{t('envImport.columns.status')}</th>
              <th className="px-3 py-2 font-medium">{t('envImport.columns.value')}</th>
              <th className="px-3 py-2 font-medium">{t('envImport.columns.vault')}</th>
              <th className="px-3 py-2 font-medium">{t('envImport.columns.name')}</th>
            </tr>
          </thead>
          <tbody>
            {preview.rows.map((row) => (
              <ReviewRow
                key={row.key}
                row={row}
                choice={choices[row.key] ?? { on: false, name: row.suggestedName, link: false }}
                vaultAllowed={preview.vaultAllowed}
                onChange={(next) => onChoices({ ...choices, [row.key]: next })}
              />
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
