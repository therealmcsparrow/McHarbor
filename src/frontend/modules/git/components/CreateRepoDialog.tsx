// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import type { UseMutationResult } from '@tanstack/react-query';
import { PERM } from '@core/auth/permissionKeys';
import type { CreateRepoInput } from '@resources/hooks/useGitRepos';
import { SecretField } from '@resources/components/secrets/SecretField';
import { secretEditsRequest, trimmedEdit, useSecretEdits } from '@resources/components/secrets/secret-field-request';
import { HostKeyField } from './HostKeyField';

const REPO_URL_PLACEHOLDER = 'https://github.com/user/repo.git';
const GLOBAL_ONLY: ['global'] = ['global'];

type AuthType = 'none' | 'token' | 'basic' | 'ssh_key';

type CreateRepoDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  createRepo: UseMutationResult<unknown, Error, CreateRepoInput>;
};

export function CreateRepoDialog({ open: isOpen, onOpenChange, createRepo }: CreateRepoDialogProps) {
  const { t } = useTranslation('common');
  const [repoName, setRepoName] = useState('');
  const [repoUrl, setRepoUrl] = useState('');
  const [repoBranch, setRepoBranch] = useState('main');
  const [authType, setAuthType] = useState<AuthType>('none');
  const [hostKeys, setHostKeys] = useState('');
  const [resetKey, setResetKey] = useState(0);
  const secretEdits = useSecretEdits<'credentialRef' | 'sshPassphrase' | 'apiToken'>();

  // A field's edit is meaningless once its input is gone, so it is dropped with the input.
  const forgetSecrets = () => {
    secretEdits.reset();
    setResetKey((key) => key + 1);
  };

  const reset = () => {
    setRepoName('');
    setRepoUrl('');
    setRepoBranch('main');
    setAuthType('none');
    setHostKeys('');
    forgetSecrets();
  };

  const handleOpenChange = (next: boolean) => {
    if (!next) forgetSecrets();
    onOpenChange(next);
  };

  const isSSH = authType === 'ssh_key';
  const credentialEdit = secretEdits.edits.credentialRef;
  const hasCredential = Boolean(credentialEdit?.secretId || credentialEdit?.value?.trim());
  // gitssh refuses to dial a repository with no pinned host key (ErrHostKeyNotPinned),
  // so an SSH repository saved without one could never sync.
  const missingSSH = isSSH && (!hasCredential || !hostKeys.trim());

  const handleCreate = () => {
    if (!repoName.trim() || !repoUrl.trim() || missingSSH) return;
    createRepo.mutate(
      {
        name: repoName.trim(),
        url: repoUrl.trim(),
        branch: repoBranch.trim() || 'main',
        authType,
        ...secretEditsRequest({ ...secretEdits.edits, apiToken: trimmedEdit(secretEdits.edits.apiToken) }),
        ...(isSSH ? { hostKeys } : {}),
      },
      {
        onSuccess: () => {
          onOpenChange(false);
          reset();
        },
      },
    );
  };

  const authOptions = [
    { value: 'none', label: t('git.auth.none') },
    { value: 'token', label: t('git.auth.token') },
    { value: 'basic', label: t('git.auth.basic') },
    { value: 'ssh_key', label: t('git.auth.sshKey') },
  ];

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('git.addTitle')}</DialogTitle>
          <DialogDescription>{t('git.addDescription')}</DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <div>
            <Label className="mb-2">{t('git.nameLabel')}</Label>
            <Input
              type="text"
              value={repoName}
              onChange={(e) => setRepoName(e.target.value)}
              placeholder={t('placeholders.repoName')}
            />
          </div>
          <div>
            <Label className="mb-2">{t('git.repoUrlLabel')}</Label>
            <Input
              type="text"
              value={repoUrl}
              onChange={(e) => setRepoUrl(e.target.value)}
              placeholder={REPO_URL_PLACEHOLDER}
            />
          </div>
          <div>
            <Label className="mb-2">{t('git.branchLabel')}</Label>
            <Input
              type="text"
              value={repoBranch}
              onChange={(e) => setRepoBranch(e.target.value)}
              placeholder={t('placeholders.branch')}
            />
          </div>
          <div>
            <Label className="mb-2">{t('git.auth.label')}</Label>
            <Select
              value={authType}
              onChange={(v) => {
                setAuthType(v as AuthType);
                forgetSecrets();
              }}
              options={authOptions}
              ariaLabel={t('git.auth.label')}
            />
          </div>
          {(authType === 'token' || authType === 'basic') && (
            <SecretField
              label={authType === 'token' ? t('git.auth.tokenLabel') : t('git.auth.basicLabel')}
              link={null}
              onChange={secretEdits.onChange('credentialRef')}
              allowedScopes={GLOBAL_ONLY}
              resetKey={resetKey}
            />
          )}
          {isSSH && (
            <>
              <div>
                <SecretField
                  label={t('git.ssh.keyLabel')}
                  link={null}
                  onChange={secretEdits.onChange('credentialRef')}
                  allowedScopes={GLOBAL_ONLY}
                  resetKey={resetKey}
                  multiline
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.keyHint')}</p>
              </div>
              <div>
                <SecretField
                  label={t('git.ssh.passphraseLabel')}
                  link={null}
                  onChange={secretEdits.onChange('sshPassphrase')}
                  allowedScopes={GLOBAL_ONLY}
                  resetKey={resetKey}
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.passphraseHint')}</p>
              </div>
              <div>
                <SecretField
                  label={t('git.ssh.apiTokenLabel')}
                  link={null}
                  onChange={secretEdits.onChange('apiToken')}
                  allowedScopes={GLOBAL_ONLY}
                  resetKey={resetKey}
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.apiTokenHint')}</p>
              </div>
              <HostKeyField repoUrl={repoUrl} value={hostKeys} onChange={setHostKeys} />
            </>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => handleOpenChange(false)}>
            {t('actions.cancel')}
          </Button>
          <Button
            permission={PERM.GIT_MANAGE}
            onClick={handleCreate}
            disabled={createRepo.isPending || !repoName.trim() || !repoUrl.trim() || missingSSH}
          >
            {createRepo.isPending ? t('git.adding') : t('git.addRepository')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
