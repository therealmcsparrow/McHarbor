// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconArchive, IconDownload, IconHistory } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { LogViewer } from '@resources/components/LogViewer';
import { Skeleton } from '@resources/components/ui/Skeleton';
import { Select } from '@resources/components/ui/Select';
import { TableFilterBar } from '@resources/layout/table-page/TableFilterBar';
import { DegradedStateBanner } from '@resources/components/DegradedStateBanner';
import type { SearchMode } from '@resources/utils/search-filter';
import { placeholderKeys } from '@resources/utils/listKeys';
import type { PluginCapability } from '@core/plugins/loaderTypes';
import {
  STORED_RANGES,
  storedWindow,
  useStoredLabels,
  useStoredLogs,
  type StoredLine,
  type StoredRange,
  type StoredSearch,
} from '../hooks/useStoredLogs';

const STORED_SKELETON_IDS = placeholderKeys('stored-log-skeleton', 10);

type Props = { store: PluginCapability };

function formatLine(l: StoredLine): string {
  const where = l.labels?.container ?? l.labels?.pod ?? '';
  return where ? `${l.ts} [${where}] ${l.line}` : `${l.ts} ${l.line}`;
}

function downloadText(fileName: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/plain' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
}

/** Searches the log store a plugin declared: a fixed time span, its label filters and the line text. */
export function StoredLogsPanel({ store }: Props) {
  const { t } = useTranslation('common');
  const filters = useMemo(() => store.filters ?? [], [store.filters]);
  const [range, setRange] = useState<StoredRange>(STORED_RANGES[0]);
  const [labels, setLabels] = useState<Record<string, string>>({});
  const [text, setText] = useState('');
  const [mode, setMode] = useState<SearchMode>('contains');
  const [span, setSpan] = useState(() => storedWindow('1h', Date.now()));
  const search: StoredSearch = useMemo(
    () => ({ ...span, labels, text, mode }),
    [span, labels, text, mode],
  );
  const logs = useStoredLogs(search, true);
  const labelValues = useStoredLabels(span, true);
  const lines = useMemo(
    () => (logs.data?.pages ?? []).flatMap((page) => page?.lines ?? []).map(formatLine),
    [logs.data],
  );

  // A single-tenant store tells environments apart by a label any shipper can set.
  const shared = (logs.data?.pages ?? []).some((page) => page?.shared === true);

  const changeRange = (next: StoredRange) => {
    setRange(next);
    setSpan(storedWindow(next, Date.now()));
  };
  const clear = () => {
    setLabels({});
    setText('');
    setMode('contains');
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col space-y-4">
      <DegradedStateBanner
        error={logs.error}
        failureCount={logs.failureCount}
        updatedAt={logs.errorUpdatedAt}
        onRetry={() => void logs.refetch()}
      />
      {shared && (
        <div>
          <Badge variant="warning">{t('logs.storedShared')}</Badge>
        </div>
      )}
      <TableFilterBar
        search={{
          value: text,
          onChange: setText,
          mode,
          onModeChange: setMode,
          placeholder: t('logs.storedSearchPlaceholder'),
        }}
        onClearFilters={clear}
        filters={
          <>
            <Select
              value={range}
              onChange={(v) => changeRange(v as StoredRange)}
              ariaLabel={t('logs.timeRange')}
              options={[
                { value: '1h', label: t('logs.storedRange1h') },
                { value: '6h', label: t('logs.storedRange6h') },
                { value: '24h', label: t('logs.storedRange24h') },
                { value: '7d', label: t('logs.storedRange7d') },
                { value: '30d', label: t('logs.storedRange30d') },
              ]}
              className="w-40"
            />
            {filters.map((f) => (
              <Select
                key={f.key}
                value={labels[f.key] ?? ''}
                onChange={(v) => setLabels((prev) => ({ ...prev, [f.key]: v }))}
                ariaLabel={t(f.labelKey, { ns: store.labelNs })}
                options={[
                  { value: '', label: t('logs.storedAnyLabel', { label: t(f.labelKey, { ns: store.labelNs }) }) },
                  ...(labelValues.data?.[f.key] ?? []).map((v) => ({ value: v, label: v })),
                ]}
                className="w-48"
              />
            ))}
          </>
        }
        toolbar={
          <Button
            variant="outline"
            size="sm"
            onClick={() => downloadText(`stored-logs-${span.end}.log`, lines.join('\n'))}
            disabled={lines.length === 0}
          >
            <IconDownload className="h-4 w-4" />
            {t('logs.export')}
          </Button>
        }
      />
      {logs.isLoading ? (
        <div className="min-h-0 flex-1 space-y-2 overflow-hidden rounded-lg border border-border bg-background p-4">
          {STORED_SKELETON_IDS.map((id) => (
            <Skeleton key={id} className="h-3 w-full" />
          ))}
        </div>
      ) : lines.length === 0 ? (
        <div className="flex min-h-0 flex-1 items-center justify-center rounded-lg border border-border bg-background text-muted-foreground">
          <IconArchive className="mr-2 h-5 w-5" />
          {t('logs.storedEmpty')}
        </div>
      ) : (
        <LogViewer colorizeSeverity lines={lines} className="min-h-0 flex-1" />
      )}
      {logs.hasNextPage ? (
        <div className="flex justify-center">
          <Button
            variant="outline"
            size="sm"
            onClick={() => void logs.fetchNextPage()}
            disabled={logs.isFetchingNextPage}
          >
            <IconHistory className="h-4 w-4" />
            {t('logs.storedLoadOlder')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
