// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPackage } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { Alert } from '@resources/components/ui/Alert';
import { Input } from '@resources/components/ui/Input';
import { TablePage } from '@resources/layout/TablePage';
import { useSBOMSearch, type SBOMSearchHit } from '@resources/hooks/useSBOM';
import { truncateId } from '@resources/utils/format';

const DEBOUNCE_MS = 300;
const DIGEST_PREFIX = 'sha256:';

function shortDigest(digest: string): string {
  return truncateId(digest.replace(DIGEST_PREFIX, ''));
}

function useDebounced(value: string): string {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timeout = setTimeout(() => setDebounced(value), DEBOUNCE_MS);
    return () => clearTimeout(timeout);
  }, [value]);
  return debounced;
}

function useSBOMSearchColumns(): ColumnDef<SBOMSearchHit, unknown>[] {
  const { t } = useTranslation('security');
  return useMemo(
    () => [
      {
        id: 'package',
        accessorFn: (hit) => hit.name,
        header: t('sbomSearch.column.package'),
        cell: ({ row }) => <span className="font-medium">{row.original.name}</span>,
      },
      {
        id: 'version',
        accessorFn: (hit) => hit.version,
        header: t('sbomSearch.column.version'),
        cell: ({ row }) => <span className="font-mono text-xs">{row.original.version}</span>,
      },
      {
        id: 'type',
        accessorFn: (hit) => hit.type,
        header: t('sbomSearch.column.type'),
      },
      {
        id: 'image',
        accessorFn: (hit) => hit.imageRef,
        header: t('sbomSearch.column.image'),
        cell: ({ row }) => (
          <div className="flex flex-col">
            <span className="text-sm">{row.original.imageRef}</span>
            <span className="font-mono text-[11px] text-muted-foreground">{shortDigest(row.original.imageDigest)}</span>
          </div>
        ),
      },
      {
        id: 'runningIn',
        accessorFn: (hit) => hit.containers.map((c) => `${c.environmentName}/${c.containerName}`).join(', '),
        header: t('sbomSearch.column.runningIn'),
        cell: ({ row }) =>
          row.original.containers.length === 0 ? (
            <span className="text-xs text-muted-foreground">{t('sbomSearch.notRunning')}</span>
          ) : (
            <ul className="flex flex-col gap-0.5 text-xs">
              {row.original.containers.map((c) => (
                <li key={`${c.environmentId}:${c.containerId}`}>
                  <span className="text-muted-foreground">{c.environmentName}</span> / {c.containerName}
                </li>
              ))}
            </ul>
          ),
      },
    ],
    [t],
  );
}

export default function SBOMSearchPage() {
  const { t } = useTranslation('security');
  const [queryInput, setQueryInput] = useState('');
  const [belowInput, setBelowInput] = useState('');
  const query = useDebounced(queryInput.trim());
  const below = useDebounced(belowInput.trim());
  const search = useSBOMSearch(query, below);
  const columns = useSBOMSearchColumns();
  const hits = useMemo(() => search.data?.hits ?? [], [search.data]);
  const unreachable = search.data?.unreachable ?? [];

  return (
    <TablePage
      id="sbom-search"
      title={t('sbomSearch.title')}
      description={t('sbomSearch.description')}
      search={{
        value: queryInput,
        onChange: setQueryInput,
        mode: 'contains',
        onModeChange: () => undefined,
        placeholder: t('sbomSearch.packagePlaceholder'),
      }}
      filters={
        <Input
          className="w-48"
          value={belowInput}
          onChange={(e) => setBelowInput(e.target.value)}
          placeholder={t('sbomSearch.belowPlaceholder')}
          aria-label={t('sbomSearch.belowPlaceholder')}
        />
      }
      banner={
        unreachable.length > 0 ? (
          <Alert variant="warning">{t('sbomSearch.unreachable', { names: unreachable.join(', ') })}</Alert>
        ) : undefined
      }
      toolbar={{ export: { filename: 'mcharbor-sbom-search' } }}
      columns={columns}
      data={hits}
      loading={search.isLoading && query !== ''}
      error={search.isError ? search.error : undefined}
      onRetry={() => void search.refetch()}
      empty={{
        icon: <IconPackage className="size-8" />,
        title: query === '' ? t('sbomSearch.emptyPrompt') : t('sbomSearch.emptyNoMatch'),
        description: query === '' ? t('sbomSearch.emptyPromptHint') : undefined,
      }}
      getRowId={(hit) => `${hit.imageDigest}|${hit.name}|${hit.version}|${hit.purl}`}
    />
  );
}
