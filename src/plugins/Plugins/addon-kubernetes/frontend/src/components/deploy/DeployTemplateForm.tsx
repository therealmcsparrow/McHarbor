// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { Textarea } from '@resources/components/ui/Textarea';
import { useClusterNames, usePreviewTemplate } from '../../hooks/useDeployTemplate';
import { KUBE_PERM } from '../../permissions';
import type { TemplateEnvVar, TemplateResult, TemplateSpec } from '../../deploy-types';
import { DeployConfirmDialog } from './DeployConfirmDialog';

const IMAGE_EXAMPLE = 'ghcr.io/example/app:1.0';
const SIZE_EXAMPLE = '5Gi';
const MOUNT_EXAMPLE = '/data';
const ENV_EXAMPLE = 'LOG_LEVEL=info';
const SYSTEM_NAMESPACES = new Set(['kube-system', 'kube-public', 'kube-node-lease']);

/** Turns NAME=value lines into variables; a line without = is kept as a name with no value. */
export function parseEnvLines(text: string): TemplateEnvVar[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '' && !line.startsWith('#'))
    .map((line) => {
      const at = line.indexOf('=');
      return at < 0 ? { name: line, value: '' } : { name: line.slice(0, at).trim(), value: line.slice(at + 1) };
    });
}

/**
 * The deployment template: one container, one replica and a volume claim for its data. Preview
 * runs the server's dry run and opens the confirm with the manifest; the create happens there.
 */
export function DeployTemplateForm() {
  const { t } = useTranslation('kubernetes');
  const names = useClusterNames();
  const preview = usePreviewTemplate();
  const ids = [useId(), useId(), useId(), useId(), useId(), useId()];
  const [workload, setWorkload] = useState('');
  const [namespace, setNamespace] = useState('');
  const [image, setImage] = useState('');
  const [port, setPort] = useState('');
  const [storageSize, setStorageSize] = useState('1Gi');
  const [mountPath, setMountPath] = useState('/data');
  const [envText, setEnvText] = useState('');
  const [shown, setShown] = useState<{ spec: TemplateSpec; result: TemplateResult } | null>(null);

  const namespaces = useMemo(
    () => (names.data?.namespaces ?? []).filter((ns) => !SYSTEM_NAMESPACES.has(ns)),
    [names.data],
  );
  const spec: TemplateSpec = {
    name: workload.trim(),
    namespace,
    image: image.trim(),
    storageSize: storageSize.trim(),
    mountPath: mountPath.trim(),
    ...(port.trim() ? { port: Number(port) } : {}),
    ...(envText.trim() ? { env: parseEnvLines(envText) } : {}),
  };
  const complete = spec.name && spec.namespace && spec.image && spec.storageSize && spec.mountPath;

  return (
    <section
      className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4"
      aria-labelledby={`${ids[0]}-title`}
    >
      <div>
        <h2 id={`${ids[0]}-title`} className="text-base font-semibold">
          {t('deploy.template.title')}
        </h2>
        <p className="text-sm text-muted-foreground">{t('deploy.template.description')}</p>
      </div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids[1]}>{t('deploy.template.name')}</Label>
          <Input id={ids[1]} value={workload} autoComplete="off" onChange={(evt) => setWorkload(evt.target.value)} />
        </div>
        <div className="flex flex-col gap-1">
          <Label>{t('deploy.template.namespace')}</Label>
          <Select
            ariaLabel={t('deploy.template.namespace')}
            value={namespace}
            onChange={setNamespace}
            placeholder={t('deploy.template.namespacePlaceholder')}
            options={namespaces.map((ns) => ({ value: ns, label: ns }))}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids[2]}>{t('deploy.template.image')}</Label>
          <Input
            id={ids[2]}
            value={image}
            placeholder={IMAGE_EXAMPLE}
            autoComplete="off"
            onChange={(evt) => setImage(evt.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids[3]}>{t('deploy.template.port')}</Label>
          <Input
            id={ids[3]}
            value={port}
            inputMode="numeric"
            placeholder="8080"
            onChange={(evt) => setPort(evt.target.value.replace(/\D/g, ''))}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids[4]}>{t('deploy.template.storageSize')}</Label>
          <Input
            id={ids[4]}
            value={storageSize}
            placeholder={SIZE_EXAMPLE}
            autoComplete="off"
            onChange={(evt) => setStorageSize(evt.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids[5]}>{t('deploy.template.mountPath')}</Label>
          <Input
            id={ids[5]}
            value={mountPath}
            placeholder={MOUNT_EXAMPLE}
            autoComplete="off"
            onChange={(evt) => setMountPath(evt.target.value)}
          />
        </div>
      </div>
      <div className="flex flex-col gap-1">
        <Label>{t('deploy.template.env')}</Label>
        <Textarea value={envText} rows={3} placeholder={ENV_EXAMPLE} onChange={(evt) => setEnvText(evt.target.value)} />
        <p className="text-xs text-muted-foreground">{t('deploy.template.envHint')}</p>
      </div>
      {preview.isError && (
        <p
          role="alert"
          className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words text-destructive"
        >
          {preview.error.message}
        </p>
      )}
      <div className="flex justify-end">
        <Button
          permission={KUBE_PERM.DEPLOY}
          disabled={!complete || preview.isPending}
          onClick={() => preview.mutate(spec, { onSuccess: (result) => setShown({ spec, result }) })}
        >
          {t('deploy.template.preview')}
        </Button>
      </div>
      {shown && (
        <DeployConfirmDialog
          spec={shown.spec}
          preview={shown.result}
          open
          onOpenChange={(next) => !next && setShown(null)}
          onSuccess={() => setShown(null)}
        />
      )}
    </section>
  );
}
