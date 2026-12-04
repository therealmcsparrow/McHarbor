// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { IconDownload, IconFileCode } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { PERM } from '@core/auth/permissionKeys';
import { useEnvironmentStore } from '@resources/stores/environment';
import {
  sbomDownloadURL,
  useGenerateSBOM,
  useImageSBOM,
  type SBOMFormat,
  type SBOMRecord,
} from '@resources/hooks/useSBOM';
import { formatBytes, timeAgo } from '@resources/utils/format';
import { ImageSBOMPackages } from './ImageSBOMPackages';

const FORMATS: SBOMFormat[] = ['cyclonedx-json', 'spdx-json'];

type ImageSBOMCardProps = {
  /** A tag when the image has one, so the stored reference reads as a name. */
  imageRef: string;
};

export function ImageSBOMCard({ imageRef }: ImageSBOMCardProps) {
  const { t } = useTranslation('images');
  const envId = useEnvironmentStore((s) => s.currentId);
  const sbom = useImageSBOM(imageRef);
  const generate = useGenerateSBOM(imageRef);
  // isPending only flips on the next render, so a double click would otherwise post twice.
  const inFlight = useRef(false);
  const start = (format: SBOMFormat) => {
    if (inFlight.current) return;
    inFlight.current = true;
    generate.mutate(format, {
      onSettled: () => {
        inFlight.current = false;
      },
    });
  };

  if (sbom.isLoading) return <CardSkeleton lines={4} className="min-h-40" />;
  if (sbom.isError || !sbom.data) {
    return <ErrorState title={t('sbom.loadFailed')} error={sbom.error} onRetry={() => void sbom.refetch()} />;
  }

  const { sboms, generatorFormats } = sbom.data;
  const stored = new Map<SBOMFormat, SBOMRecord>(sboms.map((rec) => [rec.format, rec]));
  const formatLabel = (format: SBOMFormat) =>
    format === 'cyclonedx-json' ? t('sbom.format.cyclonedx') : t('sbom.format.spdx');
  const generateReason = (format: SBOMFormat): string | undefined => {
    if (generatorFormats.length === 0) return t('sbom.noGenerator');
    if (!generatorFormats.includes(format)) return t('sbom.formatUnsupported', { format: formatLabel(format) });
    return undefined;
  };

  const reasons = [...new Set(FORMATS.map(generateReason).filter((r): r is string => r !== undefined))];

  return (
    <div className="mc-glass flex flex-col gap-5 rounded-lg p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold tracking-wider text-muted-foreground uppercase">{t('sbom.title')}</h3>
          <p className="mt-1 max-w-2xl text-xs text-muted-foreground">{t('sbom.description')}</p>
          <p className="mt-1 font-mono text-[11px] break-all text-muted-foreground">{sbom.data.imageDigest}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          {FORMATS.map((format) => {
            const reason = generateReason(format);
            return (
              <Button
                key={format}
                size="sm"
                variant="outline"
                permission={PERM.SCANS_MANAGE}
                disabled={reason !== undefined || generate.isPending}
                onClick={() => start(format)}
              >
                <IconFileCode className="h-3.5 w-3.5" />
                {generate.isPending && generate.variables === format
                  ? t('sbom.generating')
                  : t('sbom.generate', { format: formatLabel(format) })}
              </Button>
            );
          })}
        </div>
      </div>
      {reasons.length > 0 && (
        <ul className="flex flex-col gap-1 text-xs text-muted-foreground">
          {reasons.map((reason) => (
            <li key={reason}>{reason}</li>
          ))}
        </ul>
      )}

      <ul className="grid gap-2 sm:grid-cols-2">
        {FORMATS.map((format) => {
          const rec = stored.get(format);
          return (
            <li key={format} className="flex items-center justify-between gap-3 rounded-md border border-border p-3">
              <div className="min-w-0">
                <p className="text-sm font-medium text-foreground">{formatLabel(format)}</p>
                <p className="text-xs text-muted-foreground">
                  {rec
                    ? t('sbom.storedSummary', {
                        count: rec.packageCount,
                        size: formatBytes(rec.sizeBytes),
                        scanner: rec.scanner,
                        when: timeAgo(rec.updatedAt),
                      })
                    : t('sbom.notGenerated')}
                </p>
              </div>
              {rec ? (
                <Button asChild size="sm" variant="ghost" permission={PERM.SCANS_VIEW}>
                  <a href={sbomDownloadURL(imageRef, format, envId)} download>
                    <IconDownload className="h-3.5 w-3.5" />
                    {t('sbom.download')}
                  </a>
                </Button>
              ) : null}
            </li>
          );
        })}
      </ul>

      <ImageSBOMPackages imageRef={imageRef} hasSBOM={sboms.length > 0} />
    </div>
  );
}
