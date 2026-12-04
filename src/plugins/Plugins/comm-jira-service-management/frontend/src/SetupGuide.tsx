// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { Stack } from '@resources/components/ui/Layout';
import { Heading } from '@resources/components/ui/Typography';
import { RichText } from './RichText';
import type { Translate } from './useJsmValidation';

const REQUEST_STEPS = [1, 2, 3, 4, 5, 6, 7, 8, 9] as const;
const ALERT_STEPS = [1, 2, 3, 4, 5, 6] as const;

const AUTOMATION_BODY = '{"issue": {{issue.toJson}}}';

function Code({ children }: { children: string }) {
  return <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 font-mono text-xs text-foreground">{children}</pre>;
}

export function SetupGuide({ t, site }: { t: Translate; site?: string }) {
  const base = (site ?? '').trim().replace(/\/+$/, '') || 'https://<site>';
  return (
    <Stack gap={3}>
      <Heading as="h3" size="base" weight="semibold">
        {t('guide.title')}
      </Heading>
      <Heading as="h4" size="sm" weight="semibold">
        {t('guide.requestHeading')}
      </Heading>
      <ol className="ml-5 list-decimal space-y-2 text-sm text-muted-foreground marker:text-foreground">
        {REQUEST_STEPS.map((n) => (
          <li key={n}>
            <RichText text={t(`guide.request.${n}`)} />
            {n === 3 ? (
              <Code>{`${base}/rest/servicedeskapi/servicedesk\n${base}/rest/servicedeskapi/servicedesk/{id}/requesttype`}</Code>
            ) : null}
            {n === 8 ? <Code>{AUTOMATION_BODY}</Code> : null}
          </li>
        ))}
      </ol>
      <Heading as="h4" size="sm" weight="semibold">
        {t('guide.alertsHeading')}
      </Heading>
      <ol className="ml-5 list-decimal space-y-2 text-sm text-muted-foreground marker:text-foreground">
        {ALERT_STEPS.map((n) => (
          <li key={n}>
            <RichText text={t(`guide.alerts.${n}`)} />
          </li>
        ))}
      </ol>
    </Stack>
  );
}
