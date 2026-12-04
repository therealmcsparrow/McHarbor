// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Markdown } from '@resources/components/Markdown';
import {
  useAIExplain,
  useExplainAction,
  type ExplainEvidence,
  type ExplainSuggestion,
  type ExplainTarget,
} from '@resources/hooks/useAIExplain';

type ExplainPanelProps = {
  target: ExplainTarget;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

const evidenceLabelKeys = [
  'error',
  'state',
  'logs',
  'events',
  'image_changes',
  'audit',
  'alerts',
  'deploys',
  'drift',
  'incident',
] as const;

function EvidenceList({ items }: { items: ExplainEvidence[] }) {
  const { t } = useTranslation('common');
  return (
    <ul className="flex flex-col gap-2">
      {items.map((item) => (
        <li key={item.id} className="rounded-md border border-border bg-card">
          <details>
            <summary className="cursor-pointer px-3 py-2 text-sm text-foreground">
              {evidenceLabelKeys.some((k) => k === item.id) ? t(`explain.evidenceLabel.${item.id}`) : item.id}
              {item.cited && <span className="ml-2 text-xs text-primary">{t('explain.cited')}</span>}
            </summary>
            <pre className="max-h-48 overflow-auto border-t border-border bg-muted p-3 text-xs break-words whitespace-pre-wrap text-foreground">
              {item.text}
            </pre>
          </details>
        </li>
      ))}
    </ul>
  );
}

function SuggestionButtons({
  items,
  onPick,
}: {
  items: ExplainSuggestion[];
  onPick: (suggestion: ExplainSuggestion) => void;
}) {
  const { t } = useTranslation('common');
  if (items.length === 0) return <p className="text-sm text-muted-foreground">{t('explain.noSuggestions')}</p>;
  return (
    <div className="flex flex-wrap gap-2">
      {items.map((s) => (
        <Button key={s.action} variant="outline" permission={s.permission} onClick={() => onPick(s)}>
          {t(`explain.action.${s.action}`)}
        </Button>
      ))}
    </div>
  );
}

export function ExplainPanel({ target, open: isOpen, onOpenChange }: ExplainPanelProps) {
  const { t } = useTranslation('common');
  const explain = useAIExplain();
  const run = useExplainAction(target);
  const [picked, setPicked] = useState<ExplainSuggestion | null>(null);
  // Callers pass `target` as an inline object, so it is new on every render; the ref
  // keeps it to one POST /ai/explain per opening instead of one per re-render.
  const requested = useRef(false);
  const { mutate } = explain;

  useEffect(() => {
    if (!isOpen) {
      requested.current = false;
      return;
    }
    if (requested.current) return;
    requested.current = true;
    mutate(target);
  }, [isOpen, mutate, target]);

  return (
    <>
      <Dialog open={isOpen} onOpenChange={onOpenChange}>
        <DialogContent className="max-h-[85vh] max-w-2xl overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{t('explain.title')}</DialogTitle>
            <DialogDescription>{t('explain.description')}</DialogDescription>
          </DialogHeader>
          {explain.isPending && <p className="text-sm text-muted-foreground">{t('explain.loading')}</p>}
          {explain.isError && (
            <ErrorState
              variant="inline"
              error={explain.error}
              onRetry={() => {
                explain.mutate(target);
              }}
            />
          )}
          {explain.data && (
            <div className="flex flex-col gap-4">
              <section aria-label={t('explain.summary')}>
                <h3 className="mb-1 text-sm font-medium text-foreground">{t('explain.summary')}</h3>
                <Markdown source={explain.data.summary} />
              </section>
              <section aria-label={t('explain.suggestions')}>
                <h3 className="mb-2 text-sm font-medium text-foreground">{t('explain.suggestions')}</h3>
                <SuggestionButtons items={explain.data.suggestions} onPick={setPicked} />
              </section>
              <section aria-label={t('explain.evidence')}>
                <h3 className="mb-2 text-sm font-medium text-foreground">{t('explain.evidence')}</h3>
                <EvidenceList items={explain.data.evidence} />
              </section>
            </div>
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={picked !== null}
        onOpenChange={(next) => {
          if (!next) setPicked(null);
        }}
        title={t('explain.confirm.title')}
        description={
          picked
            ? t('explain.confirm.description', { action: t(`explain.action.${picked.action}`), name: target.id })
            : ''
        }
        confirmLabel={picked ? t(`explain.action.${picked.action}`) : undefined}
        variant="caution"
        loading={run.isPending}
        permission={picked?.permission}
        onConfirm={() => {
          if (!picked) return;
          run.mutate(picked.action, { onSuccess: () => setPicked(null) });
        }}
      />
    </>
  );
}
