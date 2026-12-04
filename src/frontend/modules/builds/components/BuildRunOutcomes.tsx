// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { IconDownload } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { StatusError } from '@resources/components/ui/StatusError';
import { useEnvironmentStore } from '@resources/stores/environment';
import { sbomDownloadURL, type SBOMFormat } from '@resources/hooks/useSBOM';
import { PERM } from '@core/auth/permissionKeys';
import type { BuildRedeployOutcome, BuildRun } from '../hooks/useBuilds';

// The Reason* keys in modules/builds/postbuild.go. A failed outcome's reason is redacted error
// text instead, so it goes behind StatusError rather than through t().
const SKIP_REASONS = ['not_permitted', 'permission_check_failed', 'creator_unavailable'] as const;
type SkipReason = (typeof SKIP_REASONS)[number];

function isSkipReason(reason: string | undefined): reason is SkipReason {
  return SKIP_REASONS.some((r) => r === reason);
}

// SBOM format names are standard names, identical in every locale.
const FORMAT_NAMES: Record<SBOMFormat, string> = { 'cyclonedx-json': 'CycloneDX', 'spdx-json': 'SPDX' };

const STATUS_VARIANT = { redeployed: 'success', skipped: 'warning', failed: 'destructive' } as const;

export function BuildRunOutcomes({ run }: { run: BuildRun }) {
  const { t } = useTranslation('images');
  const redeploys = run.redeploys ?? [];
  const hasSBOM = Boolean(run.sbomId || run.sbomError || run.spdxSbomId || run.spdxSbomError);
  if (!hasSBOM && redeploys.length === 0) return null;

  return (
    <div className="space-y-2 rounded-md border border-border p-2 text-xs">
      {hasSBOM && <SBOMOutcome run={run} />}
      {redeploys.length > 0 && (
        <div className="space-y-1">
          <p className="font-medium text-foreground">{t('builds.history.redeploy.title')}</p>
          <ul className="space-y-1" aria-label={t('builds.history.redeploy.title')}>
            {redeploys.map((o) => (
              <RedeployRow key={`${o.environmentId}/${o.stack}`} outcome={o} />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function SBOMOutcome({ run }: { run: BuildRun }) {
  const { t } = useTranslation('images');
  const navigate = useNavigate();
  const setEnvironment = useEnvironmentStore((s) => s.setCurrentId);
  const image = run.imageRefs[0];
  const stored = Boolean(run.sbomId || run.spdxSbomId);

  return (
    <div className="space-y-1">
      {stored && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-muted-foreground">{t('builds.history.sbom.stored')}</span>
          {image && (
            <>
              <ViewSBOMButton
                onOpen={() => {
                  // The image page reads the selected environment, and the SBOM lives on the builder.
                  setEnvironment(run.environmentId);
                  void navigate(`/images/${encodeURIComponent(image)}?env=${run.environmentId}&tab=sbom`);
                }}
              />
              {run.sbomId && <SBOMDownload image={image} envId={run.environmentId} format="cyclonedx-json" />}
              {run.spdxSbomId && <SBOMDownload image={image} envId={run.environmentId} format="spdx-json" />}
            </>
          )}
        </div>
      )}
      {!run.sbomId && run.sbomError && (
        <div className="flex items-center gap-2">
          <span className="text-muted-foreground">{t('builds.history.sbom.failed')}</span>
          <StatusError error={run.sbomError} title={t('builds.history.sbom.errorTitle')} />
        </div>
      )}
      {!run.spdxSbomId && run.spdxSbomError && (
        <div className="flex items-center gap-2">
          <span className="text-muted-foreground">{t('builds.history.sbom.spdxFailed')}</span>
          <StatusError error={run.spdxSbomError} title={t('builds.history.sbom.spdxErrorTitle')} />
        </div>
      )}
    </div>
  );
}

function SBOMDownload({ image, envId, format }: { image: string; envId: string; format: SBOMFormat }) {
  const { t } = useTranslation('images');
  return (
    <Button asChild size="sm" variant="ghost" permission={PERM.SCANS_VIEW}>
      <a href={sbomDownloadURL(image, format, envId)} download>
        <IconDownload className="size-3.5" aria-hidden="true" />
        {t('builds.history.sbom.download', { format: FORMAT_NAMES[format] })}
      </a>
    </Button>
  );
}

function ViewSBOMButton({ onOpen }: { onOpen: () => void }) {
  const { t } = useTranslation('images');
  return (
    <Button variant="link" size="sm" permission={PERM.SCANS_VIEW} onClick={onOpen}>
      {t('builds.history.sbom.view')}
    </Button>
  );
}

function RedeployRow({ outcome }: { outcome: BuildRedeployOutcome }) {
  const { t } = useTranslation('images');
  return (
    <li className="flex flex-wrap items-center gap-2">
      <span className="font-mono">{outcome.stack}</span>
      <Badge variant={STATUS_VARIANT[outcome.status]}>{t(`builds.history.redeploy.status.${outcome.status}`)}</Badge>
      {outcome.status === 'skipped' && isSkipReason(outcome.reason) && (
        <span className="text-muted-foreground">{t(`builds.history.redeploy.reason.${outcome.reason}`)}</span>
      )}
      {outcome.status === 'failed' && (
        <StatusError error={outcome.reason} title={t('builds.history.redeploy.errorTitle')} />
      )}
    </li>
  );
}
