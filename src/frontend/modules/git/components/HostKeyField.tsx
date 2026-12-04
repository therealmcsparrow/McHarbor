// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconKey, IconShieldCheck } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { Textarea } from '@resources/components/ui/Textarea';
import { PERM } from '@core/auth/permissionKeys';
import { type OfferedHostKey, useFetchHostKey } from '../hooks/useFetchHostKey';

type HostKeyFieldProps = {
  repoUrl: string;
  value: string;
  onChange: (value: string) => void;
};

function appendLine(text: string, line: string): string {
  const lines = text.split('\n').map((l) => l.trim());
  if (lines.includes(line)) return text;
  const trimmed = text.trimEnd();
  return trimmed ? `${trimmed}\n${line}` : line;
}

export function HostKeyField({ repoUrl, value, onChange }: HostKeyFieldProps) {
  const { t } = useTranslation('common');
  const fetchHostKey = useFetchHostKey(t('git.ssh.fetchFailed'));
  // Offered keys wait here until the operator trusts one; the field (and so the saved
  // repository) only ever receives a key they confirmed.
  const [offered, setOffered] = useState<OfferedHostKey[] | null>(null);

  const handleFetch = () => {
    setOffered(null);
    fetchHostKey.mutate(repoUrl.trim(), { onSuccess: (res) => setOffered(res.keys) });
  };

  const pinned = (key: OfferedHostKey) => value.split('\n').some((l) => l.trim() === key.knownHostsLine);

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <Label htmlFor="git-host-keys">{t('git.ssh.hostKeysLabel')}</Label>
        <Button
          type="button"
          variant="outline"
          size="sm"
          permission={PERM.GIT_MANAGE}
          onClick={handleFetch}
          disabled={!repoUrl.trim() || fetchHostKey.isPending}
        >
          <IconKey className="h-4 w-4" />
          {fetchHostKey.isPending ? t('git.ssh.fetching') : t('git.ssh.fetch')}
        </Button>
      </div>
      <Textarea
        id="git-host-keys"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="font-mono text-xs"
        rows={3}
        spellCheck={false}
      />
      <p className="text-xs text-muted-foreground">{t('git.ssh.hostKeysHint')}</p>
      {offered !== null && (
        <fieldset className="space-y-2 rounded-lg border border-border bg-card p-3">
          <legend className="text-sm font-medium text-foreground">{t('git.ssh.confirmTitle')}</legend>
          <p className="text-xs text-muted-foreground">{t('git.ssh.confirmDescription')}</p>
          {offered.length === 0 && <p className="text-xs text-muted-foreground">{t('git.ssh.noKeys')}</p>}
          {offered.map((key) => (
            <div key={key.fingerprint} className="flex items-center justify-between gap-2">
              <div className="min-w-0">
                <div className="text-xs text-muted-foreground">{key.algorithm}</div>
                <div className="font-mono text-xs break-all text-foreground">{key.fingerprint}</div>
              </div>
              {pinned(key) ? (
                <span className="flex items-center gap-1 text-xs text-muted-foreground">
                  <IconShieldCheck className="h-4 w-4" />
                  {t('git.ssh.trusted')}
                </span>
              ) : (
                <Button
                  type="button"
                  size="sm"
                  permission={PERM.GIT_MANAGE}
                  onClick={() => onChange(appendLine(value, key.knownHostsLine))}
                >
                  {t('git.ssh.trust')}
                </Button>
              )}
            </div>
          ))}
          <div className="flex justify-end">
            <Button type="button" variant="ghost" size="sm" onClick={() => setOffered(null)}>
              {t('actions.close')}
            </Button>
          </div>
        </fieldset>
      )}
    </div>
  );
}
