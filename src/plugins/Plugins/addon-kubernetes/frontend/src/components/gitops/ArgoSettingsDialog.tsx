// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { ConfirmDialog } from '@resources/components/ui/ConfirmDialog';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { Select } from '@resources/components/ui/Select';
import { Textarea } from '@resources/components/ui/Textarea';
import { useRemoveArgoSettings, useSaveArgoSettings } from '../../hooks/useGitOps';
import { KUBE_PERM } from '../../permissions';
import type { ArgoSettings, ArgoSettingsInput, SyncVia } from '../../gitops-types';

function sameOrigin(a: string, b: string): boolean {
  try {
    return new URL(a).origin === new URL(b).origin;
  } catch {
    return false;
  }
}

type Props = {
  settings: ArgoSettings;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

/**
 * The cluster's optional Argo CD API connection. The token and CA are write-only: the
 * form never receives them, so an empty field means "keep what is stored".
 */
export function ArgoSettingsDialog({ settings, open: isOpen, onOpenChange }: Props) {
  const { t } = useTranslation('kubernetes');
  const save = useSaveArgoSettings();
  const remove = useRemoveArgoSettings();
  const [serverUrl, setServerUrl] = useState(settings.serverUrl);
  const [token, setToken] = useState('');
  const [caCert, setCaCert] = useState('');
  const [via, setVia] = useState<SyncVia>(settings.defaultSyncVia);
  const [confirmRemove, setConfirmRemove] = useState(false);

  // Mirrors the server: a new scheme, host or port drops the stored token unless one is typed.
  const hostChanges = settings.hasToken && serverUrl.trim() !== '' && !sameOrigin(settings.serverUrl, serverUrl.trim());
  const dropsToken = hostChanges && token.trim() === '';
  const willHaveToken = (settings.hasToken && !dropsToken) || token.trim() !== '';
  const effectiveVia: SyncVia = willHaveToken ? via : 'kubernetes';

  const submit = (evt: FormEvent) => {
    evt.preventDefault();
    const input: ArgoSettingsInput = { serverUrl: serverUrl.trim(), defaultSyncVia: effectiveVia };
    if (token.trim() !== '') input.apiToken = token.trim();
    if (caCert.trim() !== '') input.caCert = caCert.trim();
    save.mutate(input, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <>
      <Dialog open={isOpen} onOpenChange={onOpenChange}>
        <DialogContent>
          <form onSubmit={submit}>
            <DialogHeader>
              <DialogTitle>{t('gitops.settings.title')}</DialogTitle>
              <DialogDescription>{t('gitops.settings.description')}</DialogDescription>
            </DialogHeader>
            <DialogBody className="flex flex-col gap-4">
              <div className="flex flex-col gap-2">
                <Label htmlFor="argocd-server-url">{t('gitops.settings.serverUrl')}</Label>
                <Input
                  id="argocd-server-url"
                  type="url"
                  value={serverUrl}
                  onChange={(evt) => setServerUrl(evt.target.value)}
                />
                <p className="text-xs text-muted-foreground">{t('gitops.settings.serverUrlHint')}</p>
                {dropsToken && (
                  <output className="block text-xs text-warning">{t('gitops.settings.hostChangeClearsToken')}</output>
                )}
              </div>
              <div className="flex flex-col gap-2">
                <Label htmlFor="argocd-token">{t('gitops.settings.token')}</Label>
                <PasswordInput
                  id="argocd-token"
                  value={token}
                  autoComplete="off"
                  onChange={(evt) => setToken(evt.target.value)}
                />
                {settings.hasToken && <p className="text-xs text-muted-foreground">{t('gitops.settings.tokenStored')}</p>}
                <p className="text-xs text-muted-foreground">{t('gitops.settings.tokenHint')}</p>
              </div>
              <div className="flex flex-col gap-2">
                <Label htmlFor="argocd-ca">{t('gitops.settings.caCert')}</Label>
                <Textarea
                  id="argocd-ca"
                  rows={4}
                  value={caCert}
                  className="font-mono text-xs"
                  onChange={(evt) => setCaCert(evt.target.value)}
                />
                {settings.hasCaCert && <p className="text-xs text-muted-foreground">{t('gitops.settings.caStored')}</p>}
                <p className="text-xs text-muted-foreground">{t('gitops.settings.caCertHint')}</p>
              </div>
              <div className="flex flex-col gap-2">
                <Label>{t('gitops.settings.defaultVia')}</Label>
                <Select
                  ariaLabel={t('gitops.settings.defaultVia')}
                  value={effectiveVia}
                  searchable={false}
                  disabled={!willHaveToken}
                  onChange={(value) => setVia(value === 'argocd' ? 'argocd' : 'kubernetes')}
                  options={[
                    { value: 'kubernetes', label: t('gitops.sync.viaKubernetes') },
                    { value: 'argocd', label: t('gitops.sync.viaArgocd') },
                  ]}
                />
                {!willHaveToken && <p className="text-xs text-muted-foreground">{t('gitops.settings.needsToken')}</p>}
              </div>
              {save.isError && (
                <p
                  role="alert"
                  className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-xs break-words text-destructive"
                >
                  {save.error.message}
                </p>
              )}
            </DialogBody>
            <DialogFooter>
              {(settings.hasToken || settings.serverUrl) && (
                <Button
                  type="button"
                  variant="destructive"
                  permission={KUBE_PERM.CLUSTERS_MANAGE}
                  onClick={() => setConfirmRemove(true)}
                >
                  {t('gitops.settings.remove')}
                </Button>
              )}
              <Button type="submit" permission={KUBE_PERM.CLUSTERS_MANAGE} disabled={save.isPending}>
                {t('gitops.settings.save')}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmRemove}
        onOpenChange={setConfirmRemove}
        title={t('gitops.settings.removeTitle')}
        description={t('gitops.settings.removeDescription')}
        confirmLabel={t('gitops.settings.remove')}
        permission={KUBE_PERM.CLUSTERS_MANAGE}
        loading={remove.isPending}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: () => {
              setConfirmRemove(false);
              onOpenChange(false);
            },
          })
        }
      />
    </>
  );
}
