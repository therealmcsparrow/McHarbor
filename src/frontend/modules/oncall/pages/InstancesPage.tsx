// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconExternalLink, IconPlus, IconTrash } from '@tabler/icons-react';
import { useSavedInstances, type SavedInstance } from '@core/pwa/savedInstances';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';

export default function InstancesPage() {
  const { t } = useTranslation('oncall');
  const instances = useSavedInstances((s) => s.instances);
  const add = useSavedInstances((s) => s.add);
  const remove = useSavedInstances((s) => s.remove);
  const [label, setLabel] = useState('');
  const [url, setUrl] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<SavedInstance | null>(null);

  function submit(evt: React.FormEvent) {
    evt.preventDefault();
    const result = add(label, url);
    if (result === 'added') {
      setLabel('');
      setUrl('');
      setError(null);
    } else {
      setError(result === 'duplicate' ? t('instances.duplicate') : t('instances.invalid'));
    }
  }

  return (
    <section aria-labelledby="oncall-instances-title" className="flex flex-col gap-3">
      <h1 id="oncall-instances-title" className="text-lg font-semibold">
        {t('instances.title')}
      </h1>
      <p className="text-sm text-muted-foreground">{t('instances.intro')}</p>
      <form onSubmit={submit} className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4">
        <div className="flex flex-col gap-1">
          <Label htmlFor="instance-name">{t('instances.nameLabel')}</Label>
          <Input
            id="instance-name"
            value={label}
            maxLength={80}
            placeholder={t('instances.namePlaceholder')}
            onChange={(evt) => setLabel(evt.target.value)}
            className="min-h-11"
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor="instance-url">{t('instances.urlLabel')}</Label>
          <Input
            id="instance-url"
            value={url}
            inputMode="url"
            placeholder={t('instances.urlPlaceholder')}
            onChange={(evt) => setUrl(evt.target.value)}
            className="min-h-11"
          />
        </div>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <Button type="submit" className="min-h-12">
          <IconPlus className="size-5" aria-hidden="true" />
          {t('instances.add')}
        </Button>
      </form>
      {instances.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('instances.empty')}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {instances.map((instance) => (
            <li key={instance.id} className="flex items-center gap-2 rounded-lg border border-border bg-card p-3">
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{instance.name}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {instance.url}
                  {instance.url === window.location.origin ? ` · ${t('instances.current')}` : ''}
                </p>
              </div>
              <Button
                asChild
                variant="outline"
                className="min-h-11"
                aria-label={t('instances.openLabel', { name: instance.name })}
              >
                <a href={instance.url}>
                  <IconExternalLink className="size-5" aria-hidden="true" />
                  {t('instances.open')}
                </a>
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11"
                aria-label={t('instances.removeLabel', { name: instance.name })}
                onClick={() => setPending(instance)}
              >
                <IconTrash className="size-5" aria-hidden="true" />
              </Button>
            </li>
          ))}
        </ul>
      )}
      <p className="text-xs text-muted-foreground">{t('instances.note')}</p>
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setPending(null);
        }}
        title={t('instances.removeTitle', { name: pending?.name ?? '' })}
        description={t('instances.removeDescription')}
        confirmLabel={t('instances.remove')}
        onConfirm={() => {
          if (pending) remove(pending.id);
          setPending(null);
        }}
      />
    </section>
  );
}
