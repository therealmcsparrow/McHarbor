// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { formatBytes } from '@resources/utils/format';
import type { PruneOutcome } from '@resources/hooks/useImageCleanup';

type PrunePreviewTableProps = {
  outcome: PruneOutcome;
};

/** What a dry run found: each image with its size, age and the reason it qualifies. */
export function PrunePreviewTable({ outcome }: PrunePreviewTableProps) {
  const { t } = useTranslation('images');
  if (outcome.candidates.length === 0) {
    return (
      <output className="block rounded-md border border-border bg-muted p-3 text-xs text-muted-foreground">
        {t('cleanup.preview.empty')}
      </output>
    );
  }
  return (
    <div className="space-y-2">
      <output className="block text-xs text-muted-foreground">
        {t('cleanup.preview.summary', {
          count: outcome.candidates.length,
          size: formatBytes(outcome.SpaceReclaimed),
        })}
      </output>
      <div className="max-h-56 overflow-auto rounded-md border border-border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('cleanup.preview.image')}</TableHead>
              <TableHead>{t('cleanup.preview.size')}</TableHead>
              <TableHead>{t('cleanup.preview.age')}</TableHead>
              <TableHead>{t('cleanup.preview.reason')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {outcome.candidates.map((candidate) => (
              <TableRow key={candidate.id}>
                <TableCell className="max-w-48 truncate font-mono text-xs" title={candidate.name}>
                  {candidate.name}
                </TableCell>
                <TableCell className="text-xs">{formatBytes(candidate.size)}</TableCell>
                <TableCell className="text-xs">{t('cleanup.preview.days', { count: candidate.ageDays })}</TableCell>
                <TableCell className="text-xs">{t(`cleanup.reason.${candidate.reason}`)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}
