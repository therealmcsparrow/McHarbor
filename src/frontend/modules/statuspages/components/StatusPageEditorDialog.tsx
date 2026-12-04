// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconPlus, IconX } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { PERM } from '@core/auth/permissionKeys';
import { useEnvironmentStore } from '@resources/stores/environment';
import {
  useSaveStatusPage,
  type StatusPage,
  type StatusPageInput,
  type StatusPageItemInput,
} from '../hooks/useStatusPages';

type EditorProps = { open: boolean; page: StatusPage | null; onClose: () => void };

export function StatusPageEditorDialog({ open: isOpen, page, onClose }: EditorProps) {
  return (
    <Dialog open={isOpen} onOpenChange={(next) => !next && onClose()}>
      {isOpen && <EditorBody key={page?.id ?? 'new'} page={page} onClose={onClose} />}
    </Dialog>
  );
}

const draftFrom = (page: StatusPage | null): StatusPageInput => ({
  slug: page?.slug ?? '',
  title: page?.title ?? '',
  description: page?.description ?? '',
  published: page?.published ?? false,
  showIncidents: page?.showIncidents ?? true,
  items:
    page?.items.map(({ kind, environmentId, ref, displayName }) => ({ kind, environmentId, ref, displayName })) ?? [],
});

let rowSeq = 0;
const newRowId = () => `row-${rowSeq++}`;

function EditorBody({ page, onClose }: { page: StatusPage | null; onClose: () => void }) {
  const { t } = useTranslation('statuspages');
  const save = useSaveStatusPage();
  const environments = useEnvironmentStore((s) => s.environments);
  const [draft, setDraft] = useState<StatusPageInput>(() => draftFrom(page));
  // Items carry no id until saved and can be removed from the middle, so each row keeps a
  // client id beside it; an index key would move typed text to the wrong row.
  const [rowIds, setRowIds] = useState<string[]>(() => draft.items.map(newRowId));
  const envOptions = environments.map((env) => ({ value: env.id, label: env.name }));
  const kindOptions = [
    { value: 'stack', label: t('kind.stack') },
    { value: 'container', label: t('kind.container') },
  ];

  const patchItem = (index: number, patch: Partial<StatusPageItemInput>) =>
    setDraft((d) => ({ ...d, items: d.items.map((item, i) => (i === index ? { ...item, ...patch } : item)) }));
  const addItem = () => {
    setDraft((d) => ({
      ...d,
      items: [...d.items, { kind: 'stack', environmentId: environments[0]?.id ?? '', ref: '', displayName: '' }],
    }));
    setRowIds((ids) => [...ids, newRowId()]);
  };
  const removeItem = (index: number) => {
    setDraft((d) => ({ ...d, items: d.items.filter((_, i) => i !== index) }));
    setRowIds((ids) => ids.filter((_, i) => i !== index));
  };
  const rows = draft.items.map((item, index) => ({ rowId: rowIds[index] ?? `row-missing-${index}`, item, index }));
  const submit = () => save.mutate({ id: page?.id ?? null, input: draft }, { onSuccess: onClose });

  return (
    <DialogContent className="max-w-3xl">
      <DialogHeader>
        <DialogTitle>{page ? t('editor.editTitle') : t('editor.createTitle')}</DialogTitle>
        <DialogDescription>{t('description')}</DialogDescription>
      </DialogHeader>
      <DialogBody className="space-y-6">
        <div className="grid gap-5 sm:grid-cols-2">
          <FormField label={t('editor.pageTitle')} htmlFor="sp-title">
            <Input
              id="sp-title"
              value={draft.title}
              maxLength={120}
              onChange={(e) => setDraft({ ...draft, title: e.target.value })}
            />
          </FormField>
          <FormField label={t('editor.address')} htmlFor="sp-slug" description={t('editor.addressHelp')}>
            <Input
              id="sp-slug"
              value={draft.slug}
              maxLength={63}
              onChange={(e) => setDraft({ ...draft, slug: e.target.value })}
            />
          </FormField>
        </div>
        <FormField label={t('editor.pageDescription')} htmlFor="sp-description">
          <Textarea
            id="sp-description"
            value={draft.description}
            maxLength={500}
            onChange={(e) => setDraft({ ...draft, description: e.target.value })}
          />
        </FormField>
        <div className="flex flex-wrap gap-6">
          <label className="flex items-center gap-2 text-sm text-foreground">
            <Switch checked={draft.showIncidents} onCheckedChange={(v) => setDraft({ ...draft, showIncidents: v })} />
            {t('editor.showIncidents')}
          </label>
          <label className="flex items-center gap-2 text-sm text-foreground">
            <Switch checked={draft.published} onCheckedChange={(v) => setDraft({ ...draft, published: v })} />
            {t('editor.publishNow')}
          </label>
        </div>
        <section className="space-y-3">
          <div>
            <h3 className="text-sm font-medium text-foreground">{t('editor.services')}</h3>
            <p className="text-xs text-muted-foreground">{t('editor.servicesHelp')}</p>
          </div>
          {draft.items.length === 0 && <p className="text-sm text-muted-foreground">{t('editor.noServices')}</p>}
          {(page?.hiddenItems ?? 0) > 0 && (
            <p className="text-sm text-muted-foreground">{t('editor.hiddenItems', { n: page?.hiddenItems })}</p>
          )}
          {rows.map(({ rowId, item, index }) => (
            <div
              key={rowId}
              className="grid items-end gap-3 rounded-md border border-border p-3 sm:grid-cols-[8rem_1fr_1fr_1fr_auto]"
            >
              <FormField label={t('editor.kind')}>
                <Select
                  value={item.kind}
                  onChange={(value) => patchItem(index, { kind: value === 'container' ? 'container' : 'stack' })}
                  options={kindOptions}
                  ariaLabel={t('editor.kind')}
                />
              </FormField>
              <FormField label={t('editor.environment')}>
                <Select
                  value={item.environmentId}
                  onChange={(value) => patchItem(index, { environmentId: value })}
                  options={envOptions}
                  ariaLabel={t('editor.environment')}
                />
              </FormField>
              <FormField label={t('editor.ref')} description={t('editor.refHelp')}>
                <Input value={item.ref} maxLength={255} onChange={(e) => patchItem(index, { ref: e.target.value })} />
              </FormField>
              <FormField label={t('editor.displayName')} description={t('editor.displayNameHelp')}>
                <Input
                  value={item.displayName}
                  maxLength={80}
                  onChange={(e) => patchItem(index, { displayName: e.target.value })}
                />
              </FormField>
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('editor.removeService')}
                onClick={() => removeItem(index)}
              >
                <IconX className="size-4" aria-hidden="true" />
              </Button>
            </div>
          ))}
          {/* maxItems in modules/statuspages/model.go. An update also counts hiddenItems toward
              it server-side, so a page with hidden items can be refused below 50 here. */}
          <Button variant="outline" size="sm" disabled={draft.items.length >= 50} onClick={addItem}>
            <IconPlus className="size-4" aria-hidden="true" />
            {t('editor.addService')}
          </Button>
        </section>
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={PERM.STATUS_PAGES_MANAGE} disabled={save.isPending} onClick={submit}>
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}
