// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { formatBytes } from '@resources/utils/format';
import type { MovePlanItem } from '../hooks/useDataRootMove';
import { checkGroup } from './DataRootChecks';

/** The reasons move_plan.go and the participants report; any other code, such as an agent's, gets the generic label. */
const KNOWN_REASONS = new Set([
  'compose_project',
  'named_volume',
  'binds_root',
  'multiple_folders',
  'shared_folder',
  'reserved_folder',
  'invalid_folder',
  'no_folder',
  'target_exists',
  'compose_unparsed',
  'compose_include',
  'compose_interpolated',
  'mcharbor_container',
  'agent_container',
  'auto_remove',
  'bind_options',
  'mount_unsupported',
  'pod_spec_unknown',
]);

export const itemKey = (item: Pick<MovePlanItem, 'kind' | 'ref'>) => `${item.kind}:${item.ref}`;

/** Rounds up for a downtime estimate, which should never promise less than it takes. */
export function formatDuration(seconds: number, language: string): string {
  return formatMinutes(Math.max(1, Math.ceil(seconds / 60)), language);
}

/** Rounds to the nearest minute for a countdown, so a window that just opened reads as its full length. */
export function formatRemaining(seconds: number, language: string): string {
  return formatMinutes(Math.max(1, Math.round(seconds / 60)), language);
}

function formatMinutes(minutes: number, language: string): string {
  const [value, unit] = minutes >= 120 ? [Math.ceil(minutes / 60), 'hour'] : [minutes, 'minute'];
  return new Intl.NumberFormat(language, { style: 'unit', unit, unitDisplay: 'long' }).format(value);
}

type MoveRowProps = {
  item: MovePlanItem;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  language: string;
};

export function MoveRow({ item, checked, onCheckedChange, language }: MoveRowProps) {
  const { t } = useTranslation('environments');
  const kindName = useKindName();
  const delegated = item.delegate === true;
  const skipped = (item.skipped ?? []).length;
  const reason = item.notMovable && KNOWN_REASONS.has(item.notMovable) ? item.notMovable : 'other';
  return (
    <li className="rounded-md border border-border bg-card p-3">
      <div className="flex items-start gap-3">
        <Checkbox
          checked={checked}
          disabled={!item.movable}
          onCheckedChange={(value) => onCheckedChange(value === true)}
          aria-label={t('dataRoot.move.tick', { name: item.name })}
          className="mt-1"
        />
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium text-foreground">{item.name}</span>
            <Badge variant="outline">{kindName(item.kind, item.labelNs, item.labelKey)}</Badge>
          </div>
          {delegated && <p className="text-xs text-muted-foreground">{t('dataRoot.move.delegateNote')}</p>}
          <dl className="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[auto_1fr]">
            {!delegated && (
              <>
                <dt className="text-muted-foreground">{t('dataRoot.move.sizeLabel')}</dt>
                <dd className="text-foreground">{formatBytes(item.bytes)}</dd>
              </>
            )}
            {item.oldPath !== '' && (
              <>
                <dt className="text-muted-foreground">{t('dataRoot.move.pathLabel')}</dt>
                <dd className="font-mono break-all text-foreground">{item.oldPath}</dd>
              </>
            )}
            {item.movable && !delegated && (
              <>
                <dt className="text-muted-foreground">{t('dataRoot.move.downtimeLabel')}</dt>
                <dd className="text-foreground">
                  {t('dataRoot.move.downtimeValue', {
                    time: formatDuration(item.downtimeSeconds, language),
                  })}
                </dd>
              </>
            )}
          </dl>
          {!item.movable && (
            <p className="text-xs text-warning">
              {t('dataRoot.move.notMovableTitle')}: {t(`dataRoot.move.notMovable.${reason}`)}
            </p>
          )}
          {(item.warnings ?? [])
            .filter((check) => check.code !== 'skipped_entries')
            .map((check) => (
              <p key={`${check.code}:${check.detail ?? ''}`} className="text-xs text-warning">
                {t(`dataRoot.checks.${checkGroup(check.code)}.title`)}
              </p>
            ))}
          {skipped > 0 && <p className="text-xs text-warning">{t('dataRoot.move.skippedFiles', { count: skipped })}</p>}
        </div>
      </div>
    </li>
  );
}

/**
 * Names a workload kind. A plugin kind carries its label in the plugin's own namespace, which is
 * read only when that bundle is loaded; any other kind gets the generic label.
 */
export function useKindName() {
  const { t, i18n } = useTranslation('environments');
  return (kind: string, labelNs?: string, labelKey?: string): string => {
    if (labelNs && labelKey && i18n.exists(labelKey, { ns: labelNs })) return i18n.t(labelKey, { ns: labelNs });
    return kindLabel(kind, t);
  };
}

export function kindLabel(kind: string, t: (key: string) => string): string {
  if (kind === 'stack') return t('dataRoot.move.kindStack');
  if (kind === 'container') return t('dataRoot.move.kindContainer');
  return t('dataRoot.move.kindOther');
}
