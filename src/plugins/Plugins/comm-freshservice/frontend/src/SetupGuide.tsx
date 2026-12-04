// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { IconCopy } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Stack } from '@resources/components/ui/Layout';
import { Heading } from '@resources/components/ui/Typography';
import { copyToClipboard } from '@resources/utils/clipboard';
import { RichText } from './RichText';
import type { Translate } from './useFreshserviceValidation';

const STEPS = [
  'step1',
  'step2',
  'step3',
  'step4',
  'step5',
  'step6',
  'step7',
  'step8',
  'step9',
  'step10',
] as const;

const AUTOMATOR_BODY =
  '{"ticket_id":"{{ticket.id}}","status":"{{ticket.status}}","agent":"{{ticket.agent.name}}","tags":"{{ticket.tags}}"}';

export function SetupGuide({ t }: { t: Translate }) {
  const [copied, setCopied] = useState<'idle' | 'copied' | 'manual'>('idle');
  const copy = async () => {
    const result = await copyToClipboard(AUTOMATOR_BODY);
    setCopied(result.ok ? 'copied' : 'manual');
  };
  return (
    <Stack gap={3}>
      <Heading as="h3" size="base" weight="semibold">
        {t('guide.title')}
      </Heading>
      <ol className="ml-5 list-decimal space-y-2 text-sm text-muted-foreground marker:text-foreground">
        {STEPS.map((step) => (
          <li key={step}>
            <RichText text={t(`guide.${step}`)} />
            {step === 'step9' && (
              <Stack gap={1} className="mt-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-medium text-foreground">{t('guide.automatorBody')}</span>
                  <Button variant="ghost" size="icon" aria-label={t('guide.copy')} onClick={() => void copy()}>
                    <IconCopy size={16} aria-hidden="true" />
                  </Button>
                </div>
                <pre className="overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs text-foreground">
                  {AUTOMATOR_BODY}
                </pre>
                {copied !== 'idle' && (
                  <output className="text-xs text-muted-foreground">
                    {copied === 'copied' ? t('guide.copied') : t('guide.manualCopy')}
                  </output>
                )}
              </Stack>
            )}
          </li>
        ))}
      </ol>
    </Stack>
  );
}
