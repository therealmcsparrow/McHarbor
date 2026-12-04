// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconAlertTriangle, IconInfoCircle } from '@tabler/icons-react';
import type { ComposeNote } from '../hooks/useComposeConvert';

type ComposeConvertNotesProps = {
  notes: ComposeNote[];
};

/** Lists everything Compose could not express, so a conversion never drops something silently. */
export function ComposeConvertNotes({ notes }: ComposeConvertNotesProps) {
  const { t } = useTranslation('containers');
  if (notes.length === 0) {
    return <p className="text-xs text-muted-foreground">{t('composeConvert.notesNone')}</p>;
  }
  return (
    <ul className="space-y-1.5">
      {notes.map((note) => {
        const Icon = note.severity === 'warning' ? IconAlertTriangle : IconInfoCircle;
        return (
          <li
            key={`${note.code}|${note.service ?? ''}|${note.detail ?? ''}`}
            className="flex items-start gap-2 text-xs text-foreground"
          >
            <Icon
              aria-label={t(`composeConvert.severity.${note.severity}`)}
              className={`mt-0.5 size-4 shrink-0 ${note.severity === 'warning' ? 'text-warning' : 'text-muted-foreground'}`}
            />
            <span className="break-words">
              {t(`composeConvert.notes.${note.code}`, { service: note.service ?? '', detail: note.detail ?? '' })}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
