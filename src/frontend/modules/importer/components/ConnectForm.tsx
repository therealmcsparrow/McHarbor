// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
import { Input } from '@resources/components/ui/Input';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import { Textarea } from '@resources/components/ui/Textarea';
import { useEnvironmentList } from '@resources/hooks/useEnvironmentList';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useDetectTool, type ScanInput, type SourceKind } from '../hooks/useImports';

type Props = {
  kind: SourceKind;
  pending: boolean;
  onBack: () => void;
  onScan: (input: ScanInput) => void;
};

function Field({ id, label, hint, children }: { id: string; label: string; hint?: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="text-sm font-medium text-foreground">
        {label}
      </label>
      {children}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

function FolderFields({ kind, onScan, pending, onBack }: Props & { kind: 'dockge' | 'arcane' }) {
  const { t } = useTranslation('importer');
  const ids = useId();
  const current = useEnvironmentStore((s) => s.currentId);
  const envs = useEnvironmentList();
  const [envId, setEnvId] = useState(current);
  const [hostFolder, setHostFolder] = useState(false);
  const [roots, setRoots] = useState('');
  const [depth, setDepth] = useState('');
  const detect = useDetectTool(kind, envId, !hostFolder);
  const det = detect.data;
  const rootList = roots
    .split('\n')
    .map((r) => r.trim())
    .filter(Boolean);
  const unsupported = !hostFolder && det?.unsupported;
  return (
    <div className="space-y-4">
      <Field id={`${ids}-env`} label={t('connect.environment')}>
        <Select
          value={envId}
          onChange={setEnvId}
          ariaLabel={t('connect.environment')}
          options={(envs.data ?? []).map((e) => ({ value: e.id, label: e.name }))}
        />
      </Field>
      {!hostFolder && detect.isLoading && <p className="text-sm text-muted-foreground">{t('connect.detecting')}</p>}
      {!hostFolder && det && !det.found && <Alert variant="warning" description={t('connect.notFound')} />}
      {!hostFolder && det?.found && (
        <Alert
          variant={unsupported ? 'destructive' : 'info'}
          title={t('connect.found', { container: det.container, image: det.image })}
          description={
            unsupported
              ? t('connect.unsupported', { version: det.unsupported })
              : `${det.version ? t('connect.version', { version: det.version }) : t('connect.versionUnknown')}. ${det.running ? t('connect.running') : t('connect.stopped')} ${det.roots.join(', ')}`
          }
        />
      )}
      <label className="flex items-start gap-2 text-sm">
        <Checkbox
          checked={hostFolder}
          onCheckedChange={(v) => setHostFolder(v === true)}
          aria-label={t('connect.hostFolder')}
        />
        <span>
          {t('connect.hostFolder')}
          <span className="block text-xs text-muted-foreground">{t('connect.hostFolderHint')}</span>
        </span>
      </label>
      <Field id={`${ids}-roots`} label={t('connect.roots')} hint={t('connect.rootsHint')}>
        <Textarea
          id={`${ids}-roots`}
          value={roots}
          onChange={(e) => setRoots(e.target.value)}
          rows={3}
          className="font-mono text-xs"
        />
      </Field>
      {kind === 'arcane' && (
        <Field id={`${ids}-depth`} label={t('connect.depth')} hint={t('connect.depthHint')}>
          <Input
            id={`${ids}-depth`}
            inputMode="numeric"
            value={depth}
            onChange={(e) => setDepth(e.target.value.replace(/\D/g, ''))}
          />
        </Field>
      )}
      <div className="flex gap-2">
        <Button variant="outline" onClick={onBack}>
          {t('connect.back')}
        </Button>
        <Button
          permission={PERM.IMPORTS_MANAGE}
          permissionEnvironmentId={envId}
          disabled={pending || !envId || Boolean(unsupported) || (hostFolder && rootList.length === 0)}
          onClick={() => onScan({ kind, envId, roots: rootList, depth: depth ? Number(depth) : undefined, hostFolder })}
        >
          {pending ? t('connect.scanning') : t('connect.scan')}
        </Button>
      </div>
    </div>
  );
}

function PortainerFields({ onScan, pending, onBack }: Props) {
  const { t } = useTranslation('importer');
  const ids = useId();
  const [url, setUrl] = useState('');
  const [token, setToken] = useState('');
  const [caPem, setCaPem] = useState('');
  return (
    <div className="space-y-4">
      <Field id={`${ids}-url`} label={t('connect.url')}>
        <Input
          id={`${ids}-url`}
          value={url}
          placeholder={t('connect.urlPlaceholder')}
          onChange={(e) => setUrl(e.target.value)}
        />
      </Field>
      <Field id={`${ids}-token`} label={t('connect.token')} hint={t('connect.tokenHint')}>
        <PasswordInput
          id={`${ids}-token`}
          value={token}
          onChange={(e) => setToken(e.target.value)}
          autoComplete="off"
        />
      </Field>
      <Field id={`${ids}-ca`} label={t('connect.caPem')} hint={t('connect.caPemHint')}>
        <Textarea
          id={`${ids}-ca`}
          value={caPem}
          onChange={(e) => setCaPem(e.target.value)}
          rows={3}
          className="font-mono text-xs"
        />
      </Field>
      <Alert variant="info" description={t('connect.registriesNote')} />
      <div className="flex gap-2">
        <Button variant="outline" onClick={onBack}>
          {t('connect.back')}
        </Button>
        <Button
          permission={PERM.IMPORTS_MANAGE}
          disabled={pending || !url.trim() || !token.trim()}
          onClick={() =>
            onScan({ kind: 'portainer', url: url.trim(), token: token.trim(), caPem: caPem.trim() || undefined })
          }
        >
          {pending ? t('connect.scanning') : t('connect.scan')}
        </Button>
      </div>
    </div>
  );
}

function BackupFields({ onScan, pending, onBack }: Props) {
  const { t } = useTranslation('importer');
  const ids = useId();
  const [file, setFile] = useState<File | null>(null);
  const [password, setPassword] = useState('');
  const [secretKey, setSecretKey] = useState('');
  return (
    <div className="space-y-4">
      <Field id={`${ids}-file`} label={t('connect.file')}>
        <input
          id={`${ids}-file`}
          type="file"
          className="block w-full text-sm text-foreground"
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
        />
      </Field>
      <Field id={`${ids}-pw`} label={t('connect.password')} hint={t('connect.passwordHint')}>
        <PasswordInput
          id={`${ids}-pw`}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="off"
        />
      </Field>
      <Field id={`${ids}-key`} label={t('connect.secretKey')} hint={t('connect.secretKeyHint')}>
        <Textarea
          id={`${ids}-key`}
          value={secretKey}
          onChange={(e) => setSecretKey(e.target.value)}
          rows={2}
          className="font-mono text-xs"
        />
      </Field>
      <div className="flex gap-2">
        <Button variant="outline" onClick={onBack}>
          {t('connect.back')}
        </Button>
        <Button
          permission={PERM.IMPORTS_MANAGE}
          disabled={pending || !file}
          onClick={() => file && onScan({ kind: 'portainer-backup', file, password, secretKey })}
        >
          {pending ? t('connect.scanning') : t('connect.scan')}
        </Button>
      </div>
    </div>
  );
}

/** The Connect step: where the chosen source is read from, and its one-use credential. */
export function ConnectForm(props: Props) {
  if (props.kind === 'dockge' || props.kind === 'arcane') return <FolderFields {...props} kind={props.kind} />;
  if (props.kind === 'portainer') return <PortainerFields {...props} />;
  return <BackupFields {...props} />;
}
