// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import type { BindMount, Finding, ImportItem, MountChoice } from '../hooks/useImports';

const SEVERITY_VARIANT = { info: 'secondary', warning: 'warning', blocking: 'destructive' } as const;
const CHOICES: readonly MountChoice[] = ['keep', 'copy', 'fresh'];

/** Formats a size given in KiB with binary units. */
export function formatKiB(kib: number): string {
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let v = kib;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${v >= 10 || i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** A skipped stack's detail is its stack type, shown by its label rather than the raw key. */
export function findingDetail(t: TFunction<'importer'>, f: Pick<Finding, 'code' | 'detail'>): string {
  if (f.code === 'stack_type_not_supported' && f.detail)
    return t(`review.stackType.${f.detail as 'swarm' | 'kubernetes' | 'compose'}`);
  return f.detail ?? '';
}

export function FindingsList({ findings }: { findings: Finding[] }) {
  const { t } = useTranslation('importer');
  const shown = findings.filter((f) => f.code !== 'in_use');
  if (shown.length === 0) return <p className="text-sm text-muted-foreground">{t('item.noFindings')}</p>;
  return (
    <ul className="space-y-1 text-sm">
      {shown.map((f) => (
        <li key={`${f.code}-${f.service ?? ''}-${f.detail ?? ''}`} className="flex items-start gap-2">
          <Badge variant={SEVERITY_VARIANT[f.severity]}>{f.service ?? '•'}</Badge>
          <span>{t(`findings.${f.code}`, { detail: findingDetail(t, f) })}</span>
        </li>
      ))}
    </ul>
  );
}

type MountProps = {
  mounts: BindMount[];
  choices: Record<string, MountChoice>;
  onChange: (id: string, choice: MountChoice) => void;
  disabled: boolean;
};

/** One row per relative bind: its size, whether the old stack still uses it, and where its data goes. */
export function MountChoices({ mounts, choices, onChange, disabled }: MountProps) {
  const { t } = useTranslation('importer');
  if (mounts.length === 0) return null;
  const allowed = (m: BindMount, c: MountChoice) =>
    c === 'keep' ? m.keepAllowed : c === 'copy' ? m.copyAllowed : true;
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-semibold text-foreground">{t('mounts.title')}</h3>
      <p className="text-xs text-muted-foreground">{t('mounts.hint')}</p>
      {mounts.map((m) => {
        const current = choices[m.id] ?? m.choice;
        return (
          <div key={m.id} className="space-y-2 rounded-lg border border-border p-3">
            <p className="font-mono text-xs text-foreground">
              {m.service}: {m.source} → {m.target}
            </p>
            <p className="text-xs text-muted-foreground">
              {m.hostPath ? `${m.hostPath} · ` : ''}
              {m.sizeKiB >= 0 ? t('mounts.size', { size: formatKiB(m.sizeKiB) }) : t('mounts.sizeUnknown')} ·{' '}
              {m.inUse > 0 ? t('mounts.inUse', { count: m.inUse }) : t('mounts.notInUse')}
            </p>
            <fieldset className="flex flex-wrap gap-2 border-0 p-0">
              <legend className="sr-only">{t('mounts.choiceLabel', { source: m.source })}</legend>
              {CHOICES.map((c) => (
                <Button
                  key={c}
                  size="sm"
                  variant={current === c ? 'default' : 'outline'}
                  aria-pressed={current === c}
                  disabled={disabled || !allowed(m, c)}
                  onClick={() => onChange(m.id, c)}
                >
                  {t(`mounts.${c}`)}
                </Button>
              ))}
            </fieldset>
            <p className="text-xs text-muted-foreground">{t(`mounts.${current}Hint`)}</p>
            {!m.copyAllowed && m.copyBlocked && (
              <p className="text-xs text-muted-foreground">{t(`mounts.copyBlocked.${m.copyBlocked}`)}</p>
            )}
          </div>
        );
      })}
    </section>
  );
}

type GitProps = {
  item: ImportItem;
  mode: 'plain' | 'gitops';
  onChange: (mode: 'plain' | 'gitops') => void;
  disabled: boolean;
};

/** Where a Git-backed Portainer stack came from and what each import choice means for later changes. */
export function GitSection({ item, mode, onChange, disabled }: GitProps) {
  const { t } = useTranslation('importer');
  const git = item.meta.git;
  if (!git) return null;
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-semibold text-foreground">{t('git.title')}</h3>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
        <dt className="text-muted-foreground">{t('git.repo')}</dt>
        <dd className="font-mono break-all">{git.url}</dd>
        <dt className="text-muted-foreground">{t('git.branch')}</dt>
        <dd className="font-mono">{git.branch}</dd>
        <dt className="text-muted-foreground">{t('git.path')}</dt>
        <dd className="font-mono">{git.path}</dd>
      </dl>
      <fieldset className="flex flex-wrap gap-2 border-0 p-0">
        <legend className="sr-only">{t('git.title')}</legend>
        <Button
          size="sm"
          variant={mode === 'plain' ? 'default' : 'outline'}
          aria-pressed={mode === 'plain'}
          disabled={disabled}
          onClick={() => onChange('plain')}
        >
          {t('git.plain')}
        </Button>
        <Button size="sm" variant="outline" aria-pressed={mode === 'gitops'} disabled>
          {t('git.gitops')}
        </Button>
      </fieldset>
      <p className="text-xs text-muted-foreground">{t('git.plainHint')}</p>
      <p className="text-xs text-muted-foreground">{t('git.gitopsHint')}</p>
      {git.hasCredentials && <Alert variant="info" description={t('git.credentials')} />}
    </section>
  );
}
