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
import { Textarea } from '@resources/components/ui/Textarea';
import type { UseMutationResult } from '@tanstack/react-query';
import { PERM } from '@core/auth/permissionKeys';
import type { CreateRepoInput } from '@resources/hooks/useGitRepos';
import { HostKeyField } from './HostKeyField';

const REPO_URL_PLACEHOLDER = 'https://github.com/user/repo.git';
const SSH_KEY_PLACEHOLDER = '-----BEGIN OPENSSH PRIVATE KEY-----';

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
  const [credential, setCredential] = useState('');
  const [hostKeys, setHostKeys] = useState('');
  const [passphrase, setPassphrase] = useState('');
  const [apiToken, setApiToken] = useState('');

  const reset = () => {
    setRepoName('');
    setRepoUrl('');
    setRepoBranch('main');
    setAuthType('none');
    setCredential('');
    setHostKeys('');
    setPassphrase('');
    setApiToken('');
  };

  const isSSH = authType === 'ssh_key';
  // gitssh refuses to dial a repository with no pinned host key (ErrHostKeyNotPinned),
  // so an SSH repository saved without one could never sync.
  const missingSSH = isSSH && (!credential.trim() || !hostKeys.trim());

  const handleCreate = () => {
    if (!repoName.trim() || !repoUrl.trim() || missingSSH) return;
    createRepo.mutate(
      {
        name: repoName.trim(),
        url: repoUrl.trim(),
        branch: repoBranch.trim() || 'main',
        authType,
        ...(authType !== 'none' ? { credentialRef: credential } : {}),
        ...(isSSH ? { hostKeys } : {}),
        ...(isSSH && passphrase ? { sshPassphrase: passphrase } : {}),
        // A deploy key cannot open pull requests or post comments on the forge, so an
        // ssh_key repository carries a separate API token for that.
        ...(isSSH && apiToken.trim() ? { apiToken: apiToken.trim() } : {}),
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
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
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
              onChange={(v) => setAuthType(v as AuthType)}
              options={authOptions}
              ariaLabel={t('git.auth.label')}
            />
          </div>
          {(authType === 'token' || authType === 'basic') && (
            <div>
              <Label className="mb-2" htmlFor="git-credential">
                {authType === 'token' ? t('git.auth.tokenLabel') : t('git.auth.basicLabel')}
              </Label>
              <Input
                id="git-credential"
                type="password"
                autoComplete="off"
                value={credential}
                onChange={(e) => setCredential(e.target.value)}
              />
            </div>
          )}
          {isSSH && (
            <>
              <div>
                <Label className="mb-2" htmlFor="git-ssh-key">
                  {t('git.ssh.keyLabel')}
                </Label>
                <Textarea
                  id="git-ssh-key"
                  value={credential}
                  onChange={(e) => setCredential(e.target.value)}
                  placeholder={SSH_KEY_PLACEHOLDER}
                  className="font-mono text-xs"
                  rows={4}
                  spellCheck={false}
                  autoComplete="off"
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.keyHint')}</p>
              </div>
              <div>
                <Label className="mb-2" htmlFor="git-ssh-passphrase">
                  {t('git.ssh.passphraseLabel')}
                </Label>
                <Input
                  id="git-ssh-passphrase"
                  type="password"
                  autoComplete="off"
                  value={passphrase}
                  onChange={(ev) => setPassphrase(ev.target.value)}
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.passphraseHint')}</p>
              </div>
              <div>
                <Label className="mb-2" htmlFor="git-api-token">
                  {t('git.ssh.apiTokenLabel')}
                </Label>
                <Input
                  id="git-api-token"
                  type="password"
                  autoComplete="off"
                  value={apiToken}
                  onChange={(ev) => setApiToken(ev.target.value)}
                />
                <p className="mt-1 text-xs text-muted-foreground">{t('git.ssh.apiTokenHint')}</p>
              </div>
              <HostKeyField repoUrl={repoUrl} value={hostKeys} onChange={setHostKeys} />
            </>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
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
