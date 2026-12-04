// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconChevronLeft, IconChevronRight } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Input } from '@resources/components/ui/Input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { useSBOMPackages } from '@resources/hooks/useSBOM';

type ImageSBOMPackagesProps = {
  imageRef: string;
  hasSBOM: boolean;
};

export function ImageSBOMPackages({ imageRef, hasSBOM }: ImageSBOMPackagesProps) {
  const { t } = useTranslation('images');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const packages = useSBOMPackages(imageRef, search.trim(), page, hasSBOM);

  if (!hasSBOM) {
    return <p className="text-sm text-muted-foreground">{t('sbom.packagesEmpty')}</p>;
  }

  const items = packages.data?.items ?? [];
  const totalPages = packages.data?.total_pages ?? 1;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h4 className="text-sm font-medium text-foreground">
          {t('sbom.packagesTitle', { count: packages.data?.total ?? 0 })}
        </h4>
        <Input
          className="max-w-xs"
          value={search}
          placeholder={t('sbom.packagesSearch')}
          aria-label={t('sbom.packagesSearch')}
          onChange={(e) => {
            setSearch(e.target.value);
            setPage(1);
          }}
        />
      </div>
      {packages.isError ? (
        <ErrorState variant="inline" title={t('sbom.loadFailed')} error={packages.error} />
      ) : (
        <Table className="min-w-full">
          <TableHeader>
            <TableRow>
              <TableHead>{t('sbom.column.name')}</TableHead>
              <TableHead>{t('sbom.column.version')}</TableHead>
              <TableHead>{t('sbom.column.type')}</TableHead>
              <TableHead>{t('sbom.column.purl')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((pkg) => (
              <TableRow key={`${pkg.name}@${pkg.version}@${pkg.purl}`}>
                <TableCell className="text-sm font-medium">{pkg.name}</TableCell>
                <TableCell className="font-mono text-xs">{pkg.version}</TableCell>
                <TableCell className="text-xs text-muted-foreground">{pkg.type}</TableCell>
                <TableCell className="max-w-md font-mono text-xs break-all text-muted-foreground">{pkg.purl}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {totalPages > 1 && (
        <div className="flex items-center justify-end gap-2 text-xs text-muted-foreground">
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('sbom.previousPage')}
            disabled={page <= 1}
            onClick={() => setPage((p) => p - 1)}
          >
            <IconChevronLeft className="h-4 w-4" />
          </Button>
          <span>{t('sbom.pageOf', { page, total: totalPages })}</span>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t('sbom.nextPage')}
            disabled={page >= totalPages}
            onClick={() => setPage((p) => p + 1)}
          >
            <IconChevronRight className="h-4 w-4" />
          </Button>
        </div>
      )}
    </div>
  );
}
