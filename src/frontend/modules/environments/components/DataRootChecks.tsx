// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import type { DataRootCheck } from '../hooks/useDataRootSettings';

const KNOWN_CHECKS = new Set([
  'not_absolute',
  'denied_path',
  'not_root_owned',
  'world_writable',
  'ancestor_unsafe',
  'not_directory',
  'missing',
  'not_writable',
  'not_mounted_in_agent',
  'symlink_in_path',
  'network_filesystem',
  'cross_filesystem',
  'throughput_unmeasured',
  'skipped_entries',
  'unsupported',
]);

const OWNERSHIP_CHECKS = new Set(['not_root_owned', 'world_writable', 'ancestor_unsafe']);

/** Maps an agent check code to its translated group; a code this version does not know reads as `unknown`. */
export function checkGroup(code: string): string {
  return KNOWN_CHECKS.has(code) ? code : 'unknown';
}

type DataRootChecksProps = {
  errors: DataRootCheck[];
  warnings: DataRootCheck[];
  platform: string;
};

function CheckItem({ check, showSynologyNote }: { check: DataRootCheck; showSynologyNote: boolean }) {
  const { t } = useTranslation('environments');
  const group = checkGroup(check.code);
  return (
    <li className="space-y-0.5">
      <p className="font-medium text-foreground">{t(`dataRoot.checks.${group}.title`)}</p>
      <p className="text-xs text-muted-foreground">{t(`dataRoot.checks.${group}.fix`)}</p>
      {check.detail && <p className="font-mono text-xs break-all text-muted-foreground">{check.detail}</p>}
      {showSynologyNote && OWNERSHIP_CHECKS.has(check.code) && (
        <p className="text-xs text-warning">{t('dataRoot.synologyNoChmod')}</p>
      )}
    </li>
  );
}

/** Every failing check with its remediation; errors block the save, warnings need an acknowledgement. */
export function DataRootChecks({ errors, warnings, platform }: DataRootChecksProps) {
  const { t } = useTranslation('environments');
  const synology = platform.toLowerCase().includes('synology');
  return (
    <div className="space-y-3">
      {errors.length > 0 && (
        <Alert variant="destructive" title={t('dataRoot.errorsTitle')}>
          <ul className="space-y-2">
            {errors.map((check) => (
              <CheckItem key={`${check.code}:${check.detail ?? ''}`} check={check} showSynologyNote={false} />
            ))}
          </ul>
        </Alert>
      )}
      {warnings.length > 0 && (
        <Alert variant="warning" title={t('dataRoot.warningsTitle')}>
          <ul className="space-y-2">
            {warnings.map((check) => (
              <CheckItem key={`${check.code}:${check.detail ?? ''}`} check={check} showSynologyNote={synology} />
            ))}
          </ul>
        </Alert>
      )}
    </div>
  );
}
