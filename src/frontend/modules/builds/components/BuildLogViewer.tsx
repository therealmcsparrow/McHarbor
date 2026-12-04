// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Spinner } from '@resources/components/ui/Spinner';
import { useBuildRunLog } from '../hooks/useBuilds';

export function BuildLogViewer({ runId }: { runId: string }) {
  const { t } = useTranslation('images');
  const log = useBuildRunLog(runId);
  const end = useRef<HTMLDivElement>(null);
  const text = log.data?.text ?? '';

  // Follows the tail while the build runs, the way a terminal would.
  useEffect(() => {
    end.current?.scrollIntoView({ block: 'end' });
  }, [text]);

  if (log.isError) return <ErrorState error={log.error} onRetry={() => void log.refetch()} />;
  if (log.isLoading) return <Spinner />;
  return (
    <div className="max-h-[420px] min-h-[200px] overflow-auto rounded-md border border-border bg-muted/40 p-3">
      <pre className="font-mono text-xs break-words whitespace-pre-wrap text-foreground">
        {text || t('builds.log.empty')}
      </pre>
      <div ref={end} />
    </div>
  );
}
