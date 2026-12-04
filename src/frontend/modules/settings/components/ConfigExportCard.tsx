// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconDownload } from '@tabler/icons-react';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Spinner } from '@resources/components/ui/Spinner';
import { kindLabel, useConfigKinds, useExportConfig } from '../hooks/useConfigSync';

export function ConfigExportCard() {
  const { t } = useTranslation('configsync');
  const kinds = useConfigKinds();
  const exportConfig = useExportConfig();
  // Unchecked kinds are tracked rather than checked ones, so every kind the
  // server lists is exported until the operator opts one out.
  const [excluded, setExcluded] = useState<Set<string>>(new Set());
  const [format, setFormat] = useState<'yaml' | 'zip'>('zip');

  const chosen = (kinds.data ?? []).map((k) => k.name).filter((kindName) => !excluded.has(kindName));

  const toggle = (kindName: string, on: boolean) =>
    setExcluded((prev) => {
      const next = new Set(prev);
      if (on) next.delete(kindName);
      else next.add(kindName);
      return next;
    });

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('export.title')}</CardTitle>
        <CardDescription>{t('export.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {kinds.isLoading && <Spinner />}
        {kinds.isError && <ErrorState error={kinds.error} onRetry={() => void kinds.refetch()} />}
        {kinds.data && (
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium text-foreground">{t('export.kinds')}</legend>
            {kinds.data.map((kind) => (
              <div key={kind.name} className="flex items-center gap-2">
                <Checkbox
                  id={`config-kind-${kind.name}`}
                  checked={!excluded.has(kind.name)}
                  onCheckedChange={(v) => toggle(kind.name, v === true)}
                />
                <Label htmlFor={`config-kind-${kind.name}`}>{kindLabel(t, kind.name)}</Label>
              </div>
            ))}
          </fieldset>
        )}
        <div className="flex flex-wrap items-end gap-3">
          <div className="min-w-[240px] space-y-1">
            <Label>{t('export.format')}</Label>
            <Select
              ariaLabel={t('export.format')}
              value={format}
              onChange={(v) => setFormat(v === 'yaml' ? 'yaml' : 'zip')}
              options={[
                { value: 'zip', label: t('export.formatZip') },
                { value: 'yaml', label: t('export.formatYaml') },
              ]}
            />
          </div>
          <Button
            permission={PERM.CONFIG_SYNC_VIEW}
            disabled={chosen.length === 0 || exportConfig.isPending}
            onClick={() => exportConfig.mutate({ kinds: chosen, format })}
          >
            <IconDownload className="size-4" aria-hidden />
            {t('export.download')}
          </Button>
        </div>
        {kinds.data && chosen.length === 0 && <p className="text-sm text-muted-foreground">{t('export.noKinds')}</p>}
      </CardContent>
    </Card>
  );
}
