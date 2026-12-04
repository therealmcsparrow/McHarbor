// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { IconCopy } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Stack } from '@resources/components/ui/Layout';
import { Heading } from '@resources/components/ui/Typography';
import { copyToClipboard } from '@resources/utils/clipboard';
import type { Translate } from './useOpenTextValidation';

const STEPS = ['step1', 'step2', 'step3', 'step4', 'step5', 'step6', 'step7', 'step8', 'step9', 'step10'] as const;

// Machine syntax for the Integration Studio REST action, so it is not translated.
const PAYLOAD = JSON.stringify({
  Id: '${entity.Id}',
  Status: '${entity.Status}',
  PhaseId: '${entity.PhaseId}',
  ExternalId: '${entity.ExternalProcessReference}',
  Assignee: '${entity.AssignedToPerson.Name}',
  Solution: '${entity.Solution}',
  LastUpdateTime: '${entity.LastUpdateTime}',
});

export function SetupGuide({ t }: { t: Translate }) {
  const [copied, setCopied] = useState<'idle' | 'copied' | 'manual'>('idle');
  const copy = async () => {
    const result = await copyToClipboard(PAYLOAD);
    setCopied(result.ok ? 'copied' : 'manual');
  };
  return (
    <Stack gap={3}>
      <Heading as="h3" size="base" weight="semibold">
        {t('guide.title')}
      </Heading>
      <p className="text-sm text-muted-foreground">{t('guide.intro')}</p>
      <ol className="ml-5 list-decimal space-y-2 text-sm text-muted-foreground marker:text-foreground">
        {STEPS.map((step) => (
          <li key={step}>{t(`guide.${step}`)}</li>
        ))}
      </ol>
      <Stack gap={1}>
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs font-medium text-foreground">{t('guide.payloadLabel')}</span>
          <Button variant="ghost" size="icon" aria-label={t('guide.copy')} onClick={() => void copy()}>
            <IconCopy size={16} aria-hidden="true" />
          </Button>
        </div>
        <pre className="overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs text-foreground">{PAYLOAD}</pre>
        {copied !== 'idle' && (
          <output className="text-xs text-muted-foreground">
            {copied === 'copied' ? t('guide.copied') : t('guide.manualCopy')}
          </output>
        )}
      </Stack>
      <p className="text-xs text-muted-foreground">{t('guide.securityNote')}</p>
    </Stack>
  );
}
