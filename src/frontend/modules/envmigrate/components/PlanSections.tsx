// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { formatBytes, formatSeconds, type Finding, type Plan } from '../hooks/useEnvMigrate';

const TH = 'px-3 py-2 text-left font-medium';
const TD = 'px-3 py-2';

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-semibold text-foreground">{title}</h3>
      <div className="overflow-x-auto rounded-lg border border-border">{children}</div>
    </section>
  );
}

/** FindingList shows every finding with its severity; blocking ones stop the start. */
export function FindingList({ findings }: { findings: Finding[] }) {
  const { t } = useTranslation('envmigrate');
  if (findings.length === 0) return <p className="text-sm text-muted-foreground">{t('plan.noFindings')}</p>;
  return (
    <ul className="space-y-1.5" aria-label={t('plan.findings')}>
      {findings.map((f) => (
        <li
          key={`${f.code}|${f.subject ?? ''}|${f.detail ?? ''}`}
          className="flex flex-wrap items-center gap-2 text-sm"
        >
          <Badge variant={f.severity === 'blocking' ? 'destructive' : 'warning'}>
            {t(`plan.severity.${f.severity}`)}
          </Badge>
          <span className="text-foreground">{t(`plan.findingCodes.${f.code}`)}</span>
          {f.subject && <span className="font-mono text-xs text-muted-foreground">{f.subject}</span>}
          {f.detail && <span className="font-mono text-xs text-muted-foreground">{f.detail}</span>}
        </li>
      ))}
    </ul>
  );
}

/** StackTable lists the stacks with their measured size and estimated downtime. */
export function StackTable({ plan }: { plan: Plan }) {
  const { t } = useTranslation('envmigrate');
  if (plan.stacks.length === 0) return null;
  return (
    <Section title={t('plan.stacks')}>
      <table className="w-full text-sm">
        <thead className="bg-muted/50 text-muted-foreground">
          <tr className="border-b border-border">
            <th className={TH}>{t('plan.columns.name')}</th>
            <th className={TH}>{t('plan.columns.group')}</th>
            <th className={TH}>{t('plan.columns.services')}</th>
            <th className={TH}>{t('plan.columns.size')}</th>
            <th className={TH}>{t('plan.columns.downtime')}</th>
          </tr>
        </thead>
        <tbody>
          {plan.stacks.map((s) => (
            <tr key={s.id} className="border-b border-border last:border-0">
              <td className={TD}>
                <span className="font-medium text-foreground">{s.name}</span>
                {s.blocked && (
                  <Badge variant="destructive" className="ml-2">
                    {t('plan.blocked')}
                  </Badge>
                )}
              </td>
              <td className={`${TD} font-mono text-xs`}>{s.group}</td>
              <td className={TD}>{s.services}</td>
              <td className={TD}>{formatBytes(s.bytes)}</td>
              <td className={TD}>{formatSeconds(s.downtimeSeconds)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}

/** ContainerTable lists the standalone containers the container move carries. */
export function ContainerTable({ plan }: { plan: Plan }) {
  const { t } = useTranslation('envmigrate');
  if (plan.containers.length === 0) return null;
  return (
    <Section title={t('plan.containers')}>
      <table className="w-full text-sm">
        <thead className="bg-muted/50 text-muted-foreground">
          <tr className="border-b border-border">
            <th className={TH}>{t('plan.columns.name')}</th>
            <th className={TH}>{t('plan.columns.image')}</th>
            <th className={TH}>{t('plan.columns.size')}</th>
          </tr>
        </thead>
        <tbody>
          {plan.containers.map((c) => (
            <tr key={c.id} className="border-b border-border last:border-0">
              <td className={TD}>{c.name}</td>
              <td className={`${TD} font-mono text-xs`}>{c.image}</td>
              <td className={TD}>{formatBytes(c.bytes)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}

/** SecretTable names each secret the moving stacks use and what happens to it; values never appear. */
export function SecretTable({ plan }: { plan: Plan }) {
  const { t } = useTranslation('envmigrate');
  if (plan.secrets.length === 0) return null;
  return (
    <Section title={t('plan.secrets')}>
      <table className="w-full text-sm">
        <thead className="bg-muted/50 text-muted-foreground">
          <tr className="border-b border-border">
            <th className={TH}>{t('plan.columns.name')}</th>
            <th className={TH}>{t('plan.columns.action')}</th>
            <th className={TH}>{t('plan.columns.stacks')}</th>
          </tr>
        </thead>
        <tbody>
          {plan.secrets.map((s) => (
            <tr key={s.id} className="border-b border-border last:border-0">
              <td className={`${TD} font-mono text-xs`}>{s.name}</td>
              <td className={TD}>{t(`plan.secretActions.${s.action}`)}</td>
              <td className={TD}>{s.stacks.join(', ')}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}

type FolderProps = { plan: Plan; selected: string[]; onToggle: (path: string, on: boolean) => void };

/** FolderTable lists every host folder the stacks bind; only a folder outside the data root is tickable. */
export function FolderTable({ plan, selected, onToggle }: FolderProps) {
  const { t } = useTranslation('envmigrate');
  if (plan.folders.length === 0) return null;
  return (
    <Section title={t('plan.folders')}>
      <p className="border-b border-border px-3 py-2 text-xs text-muted-foreground">{t('plan.foldersHint')}</p>
      <ul className="divide-y divide-border">
        {plan.folders.map((f) => (
          <li key={f.path} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
            {f.dataRoot || f.refused ? (
              <Badge variant={f.refused ? 'secondary' : 'info'}>
                {f.refused ? t('plan.refused') : t('plan.dataRoot')}
              </Badge>
            ) : (
              <Checkbox
                aria-label={f.path}
                checked={selected.includes(f.path)}
                onCheckedChange={(v) => onToggle(f.path, v === true)}
              />
            )}
            <span className="font-mono text-xs text-foreground">{f.path}</span>
            <span className="text-xs text-muted-foreground">{f.stacks.join(', ')}</span>
            {(f.dataRoot || f.selected) && (
              <span className="text-xs text-muted-foreground">{formatBytes(f.bytes)}</span>
            )}
          </li>
        ))}
      </ul>
    </Section>
  );
}

/** NotMovedTable lists what stays on the old host and why. */
export function NotMovedTable({ plan }: { plan: Plan }) {
  const { t } = useTranslation('envmigrate');
  if (plan.notMoved.length === 0) return null;
  return (
    <Section title={t('plan.notMoved')}>
      <table className="w-full text-sm">
        <tbody>
          {plan.notMoved.map((n) => (
            <tr key={`${n.kind}|${n.name}`} className="border-b border-border last:border-0">
              <td className={TD}>{n.name}</td>
              <td className={TD}>{t(`run.kinds.${n.kind}`)}</td>
              <td className={`${TD} text-muted-foreground`}>{t(`plan.notMovedReasons.${n.reason}`)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}
