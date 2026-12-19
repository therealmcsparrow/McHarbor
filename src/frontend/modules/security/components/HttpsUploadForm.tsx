// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId, useRef, useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFileImport, IconUpload } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { Textarea } from '@resources/components/ui/Textarea';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { useConvertTLSFile, useSaveTLS } from '@resources/hooks/useTLS';
import { PERM } from '@core/auth/permissionKeys';
import type { TLSConvertResult } from '@core/types/tls';

const CERT_PLACEHOLDER = `-----BEGIN CERTIFICATE-----
...
-----END CERTIFICATE-----`;
const KEY_PLACEHOLDER = `-----BEGIN PRIVATE KEY-----
...
-----END PRIVATE KEY-----`;
const FILE_ACCEPT = '.pem,.crt,.cer,.der,.key,.pfx,.p12';
const isPfx = (file: File) => /\.(pfx|p12)$/i.test(file.name);

/**
 * Certificate, intermediate chain and key as separate fields. The server
 * stitches them in serving order and downloads a missing intermediate, so
 * the chain field may stay empty. A file of any common format is converted
 * server-side and fills whichever fields it carries.
 */
export function HttpsUploadForm() {
  const { t } = useTranslation('security');
  const saveTLS = useSaveTLS();
  const convert = useConvertTLSFile();
  const inputRef = useRef<HTMLInputElement>(null);
  const ids = { cert: useId(), chain: useId(), key: useId(), password: useId() };
  const [cert, setCert] = useState('');
  const [chain, setChain] = useState('');
  const [key, setKey] = useState('');
  const [pendingPfx, setPendingPfx] = useState<File | null>(null);
  const [password, setPassword] = useState('');

  const apply = (result: TLSConvertResult) => {
    if (result.cert) setCert(result.cert);
    if (result.chain) setChain(result.chain);
    if (result.key) setKey(result.key);
    setPendingPfx(null);
    setPassword('');
  };

  const handlePick = (changeEvent: ChangeEvent<HTMLInputElement>) => {
    const file = changeEvent.target.files?.[0];
    changeEvent.target.value = '';
    if (!file) return;
    if (isPfx(file)) {
      setPendingPfx(file);
      return;
    }
    convert.mutate({ file }, { onSuccess: apply });
  };

  const handleSave = () => {
    if (!cert.trim() || !key.trim()) return;
    saveTLS.mutate(
      { cert: cert.trim(), chain: chain.trim() || undefined, key: key.trim() },
      {
        onSuccess: () => {
          setCert('');
          setChain('');
          setKey('');
        },
      },
    );
  };

  return (
    <div className="space-y-3">
      <h4 className="font-medium text-foreground">{t('https.uploadTitle')}</h4>

      <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-3">
        <div className="flex flex-wrap items-center gap-3">
          <input
            ref={inputRef}
            type="file"
            accept={FILE_ACCEPT}
            className="hidden"
            onChange={handlePick}
            aria-label={t('https.upload.chooseFile')}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            permission={PERM.SETTINGS_MANAGE}
            disabled={convert.isPending}
            onClick={() => inputRef.current?.click()}
          >
            <IconFileImport className="size-4" />
            {t('https.upload.chooseFile')}
          </Button>
          <p className="text-xs text-muted-foreground">{t('https.upload.formats')}</p>
        </div>
        {pendingPfx && (
          <div className="flex flex-wrap items-end gap-2">
            <div className="min-w-[220px] flex-1">
              <Label htmlFor={ids.password} className="mb-1">
                {t('https.upload.pfxPassword', { name: pendingPfx.name })}
              </Label>
              <PasswordInput
                id={ids.password}
                value={password}
                onChange={(inputEvent) => setPassword(inputEvent.target.value)}
              />
            </div>
            <Button
              type="button"
              size="sm"
              permission={PERM.SETTINGS_MANAGE}
              disabled={convert.isPending}
              onClick={() => convert.mutate({ file: pendingPfx, password }, { onSuccess: apply })}
            >
              {t('https.upload.pfxOpen')}
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={() => setPendingPfx(null)}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
          </div>
        )}
      </div>

      <div>
        <Label htmlFor={ids.cert} className="mb-2">
          {t('https.certLabel')}
        </Label>
        <Textarea
          id={ids.cert}
          value={cert}
          onChange={(inputEvent) => setCert(inputEvent.target.value)}
          placeholder={CERT_PLACEHOLDER}
          className="font-mono text-xs"
          rows={6}
        />
      </div>
      <div>
        <Label htmlFor={ids.chain} className="mb-2">
          {t('https.chainLabel')}
        </Label>
        <Textarea
          id={ids.chain}
          value={chain}
          onChange={(inputEvent) => setChain(inputEvent.target.value)}
          placeholder={CERT_PLACEHOLDER}
          className="font-mono text-xs"
          rows={6}
        />
        <p className="mt-1 text-xs text-muted-foreground">{t('https.upload.chainHint')}</p>
      </div>
      <div>
        <Label htmlFor={ids.key} className="mb-2">
          {t('https.keyLabel')}
        </Label>
        <Textarea
          id={ids.key}
          value={key}
          onChange={(inputEvent) => setKey(inputEvent.target.value)}
          placeholder={KEY_PLACEHOLDER}
          className="font-mono text-xs"
          rows={6}
        />
      </div>
      <Button
        permission={PERM.SETTINGS_MANAGE}
        onClick={handleSave}
        disabled={saveTLS.isPending || !cert.trim() || !key.trim()}
      >
        <IconUpload className="size-4" />
        {saveTLS.isPending ? t('https.uploading') : t('https.uploadButton')}
      </Button>
    </div>
  );
}
