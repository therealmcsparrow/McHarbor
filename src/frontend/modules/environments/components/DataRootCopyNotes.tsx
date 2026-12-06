// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import type { DataRootMoveItem } from '../hooks/useDataRootMove';

const KNOWN_WARNINGS = new Set(['trusted_xattrs_unseen']);

/** What a move's copy stripped from the old files and what else it warned about, for one item row. */
export function DataRootCopyNotes({ item }: { item: DataRootMoveItem }) {
  const { t } = useTranslation('environments');
  const [expanded, setExpanded] = useState(false);
  const listId = useId();
  const stripped = item.stripped ?? [];
  const warnings = item.copyWarnings ?? [];
  if (stripped.length === 0 && warnings.length === 0) return null;
  return (
    <div className="space-y-1 text-xs">
      {stripped.length > 0 && (
        <div className="space-y-1">
          <p className="flex flex-wrap items-center gap-2 text-warning">
            {t('dataRoot.copyNotes.stripped', { count: stripped.length })}
            <Button
              variant="ghost"
              size="sm"
              aria-expanded={expanded}
              aria-controls={listId}
              onClick={() => setExpanded((value) => !value)}
            >
              {expanded ? t('dataRoot.copyNotes.hideFiles') : t('dataRoot.copyNotes.showFiles')}
            </Button>
          </p>
          <p className="text-muted-foreground">{t('dataRoot.copyNotes.strippedWhy')}</p>
          {expanded && (
            <ul id={listId} className="max-h-40 overflow-auto font-mono break-all text-muted-foreground">
              {stripped.map((file) => (
                <li key={file}>{file}</li>
              ))}
            </ul>
          )}
        </div>
      )}
      {warnings.map((check) => (
        <p key={`${check.code}:${check.detail ?? ''}`} className="text-warning">
          {KNOWN_WARNINGS.has(check.code)
            ? t(`dataRoot.copyNotes.warning.${check.code}`)
            : t('dataRoot.copyNotes.warning.unknown', { code: check.code })}
        </p>
      ))}
    </div>
  );
}
