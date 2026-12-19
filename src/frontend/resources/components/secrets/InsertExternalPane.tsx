// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCloudLock } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { externalReference, useSecretSources } from '@resources/hooks/useSecretSources';

type InsertExternalPaneProps = {
  /** Called with the `${secret:ext://...}` reference text. */
  onInsert: (reference: string) => void;
};

const PATH_RE = /^[A-Za-z0-9_.@:+-]+(\/[A-Za-z0-9_.@:+-]+)*$/;
const FIELD_RE = /^[A-Za-z0-9_.-]{0,128}$/;

/**
 * The picker's External tab: builds a reference to a value held by an external secret
 * manager. Like the vault tab it inserts text only; the value is fetched at deploy time.
 */
export function InsertExternalPane({ onInsert }: InsertExternalPaneProps) {
  const { t } = useTranslation('secrets');
  const { data: sources = [], isLoading } = useSecretSources();
  const [source, setSource] = useState('');
  const [path, setPath] = useState('');
  const [field, setField] = useState('');

  if (isLoading) {
    return (
      <div className="flex justify-center py-8">
        <Spinner />
      </div>
    );
  }
  if (sources.length === 0) {
    return (
      <EmptyState
        icon={<IconCloudLock className="size-5" />}
        title={t('sources.empty.title')}
        description={t('sources.insert.noSources')}
      />
    );
  }

  const cleanPath = path.trim().replace(/^\/+/, '');
  const valid =
    source !== '' && PATH_RE.test(cleanPath) && !cleanPath.split('/').includes('..') && FIELD_RE.test(field.trim());
  const reference = valid ? externalReference(source, cleanPath, field) : '';

  return (
    <div className="space-y-3">
      <FormField label={t('sources.insert.source')}>
        <Select
          value={source}
          onChange={setSource}
          options={sources.map((s) => ({ value: s.name, label: s.name, description: t(`sources.mode.${s.mode}`) }))}
          placeholder={t('sources.insert.sourcePlaceholder')}
          ariaLabel={t('sources.insert.source')}
        />
      </FormField>
      <FormField label={t('sources.insert.path')} htmlFor="insert-external-path">
        <Input
          id="insert-external-path"
          value={path}
          onChange={(e) => setPath(e.target.value)}
          placeholder={t('sources.insert.pathPlaceholder')}
        />
      </FormField>
      <FormField label={t('sources.insert.field')} htmlFor="insert-external-field">
        <Input
          id="insert-external-field"
          value={field}
          onChange={(e) => setField(e.target.value)}
          placeholder={t('sources.insert.fieldPlaceholder')}
        />
      </FormField>
      {reference !== '' && (
        <p className="font-mono text-xs break-all text-muted-foreground" aria-label={t('sources.insert.preview')}>
          {reference}
        </p>
      )}
      <div className="flex justify-end">
        <Button type="button" disabled={!valid} onClick={() => onInsert(reference)}>
          {t('sources.insert.insert')}
        </Button>
      </div>
    </div>
  );
}
