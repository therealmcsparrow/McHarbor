// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconCheck, IconCopy, IconWebhook } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Disclosure } from '@resources/components/ui/Disclosure';
import { Input } from '@resources/components/ui/Input';
import { useFlash } from '@resources/hooks/useFlash';
import { copyToClipboard } from '@resources/utils/clipboard';
import { pushWebhookUrl, usePushDeliveries } from '../hooks/usePushDeliveries';
import { PushDeliveryList } from './PushDeliveryList';

type Repo = { id: string; name: string };

type PushWebhookPanelProps = {
  repos: Repo[];
};

/** The URL a forge posts pushes to, per repository, with what the last pushes did. */
export function PushWebhookPanel({ repos }: PushWebhookPanelProps) {
  const { t } = useTranslation('gitops');
  if (repos.length === 0) return null;

  return (
    <div>
      <h3 className="text-sm font-semibold text-foreground">{t('push.title')}</h3>
      <p className="text-xs text-muted-foreground">{t('push.description')}</p>
      <p className="mb-2 text-xs text-muted-foreground">{t('push.setupGithub')}</p>
      <p className="mb-2 text-xs text-muted-foreground">{t('push.setupGitlab')}</p>
      <div className="space-y-2">
        {repos.map((repo) => (
          <PushWebhookRepo key={repo.id} repo={repo} />
        ))}
      </div>
    </div>
  );
}

function PushWebhookRepo({ repo }: { repo: Repo }) {
  const { t } = useTranslation('gitops');
  const [expanded, setExpanded] = useState(false);
  const { flashing: copied, flash } = useFlash();
  const deliveries = usePushDeliveries(repo.id, expanded);
  const url = pushWebhookUrl(window.location.origin, repo.id);

  const copy = () => {
    void copyToClipboard(url).then((result) => {
      if (result.ok) flash();
    });
  };

  return (
    <Disclosure
      className="mc-glass rounded-md"
      open={expanded}
      onOpenChange={setExpanded}
      icon={<IconWebhook className="size-4 text-muted-foreground" aria-hidden="true" />}
      title={<span className="truncate text-sm font-medium">{repo.name}</span>}
    >
      <div className="space-y-3 px-3 pb-3">
        <div className="flex items-center gap-2">
          <Input
            readOnly
            value={url}
            aria-label={t('push.urlFor', { repo: repo.name })}
            className="font-mono text-xs"
          />
          <Button variant="outline" size="icon" aria-label={t('push.copyUrlFor', { repo: repo.name })} onClick={copy}>
            {copied ? <IconCheck className="size-4" /> : <IconCopy className="size-4" />}
          </Button>
        </div>
        <PushDeliveryList query={deliveries} />
      </div>
    </Disclosure>
  );
}
