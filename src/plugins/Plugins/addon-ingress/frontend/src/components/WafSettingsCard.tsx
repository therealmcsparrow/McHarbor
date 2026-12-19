// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Select } from '@resources/components/ui/Select';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useSaveWafSettings } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafOverview } from '../types';

type Props = { overview: WafOverview };

/** Keyed on the stored settings by the caller, so the fields reseed after a save. */
export function WafSettingsCard({ overview }: Props) {
  const { t } = useTranslation('ingress');
  const save = useSaveWafSettings();
  const gate = usePermissionGate(INGRESS_PERM.WAF_MANAGE);
  const [paranoia, setParanoia] = useState(overview.settings.paranoiaLevel);
  const [threshold, setThreshold] = useState(overview.settings.inboundThreshold);
  const [bodyLimit, setBodyLimit] = useState(overview.settings.requestBodyLimitMiB);
  const dirty =
    paranoia !== overview.settings.paranoiaLevel ||
    threshold !== overview.settings.inboundThreshold ||
    bodyLimit !== overview.settings.requestBodyLimitMiB;

  let state: { tone: 'warning' | 'secondary' | 'success'; text: string };
  if (!overview.imageAvailable && !overview.active) state = { tone: 'warning', text: t('waf.imageUnavailable') };
  else if (!overview.installed) state = { tone: 'secondary', text: t('waf.notInstalled') };
  else if (overview.active) state = { tone: 'success', text: t('waf.active', { image: overview.image }) };
  else state = { tone: 'secondary', text: t('waf.inactive') };

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('waf.title')}</CardTitle>
        <CardDescription>{t('waf.intro')}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div>
          <Badge variant={state.tone} className="whitespace-normal break-all">
            {state.text}
          </Badge>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <Label>{t('waf.settings.paranoia')}</Label>
            <Select
              ariaLabel={t('waf.settings.paranoia')}
              value={String(paranoia)}
              onChange={(v) => setParanoia(Number(v))}
              options={[1, 2, 3, 4].map((n) => ({ value: String(n), label: String(n) }))}
              searchable={false}
              disabled={gate.denied}
            />
            <p className="text-xs text-muted-foreground">{t('waf.settings.paranoiaHelp')}</p>
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="waf-threshold">{t('waf.settings.threshold')}</Label>
            <NumberInput
              id="waf-threshold"
              value={threshold}
              onChange={setThreshold}
              min={1}
              max={100}
              disabled={gate.denied}
            />
            <p className="text-xs text-muted-foreground">{t('waf.settings.thresholdHelp')}</p>
          </div>
          <div className="flex flex-col gap-1.5 sm:col-span-2">
            <Label htmlFor="waf-body-limit">{t('waf.settings.bodyLimit')}</Label>
            <NumberInput
              id="waf-body-limit"
              value={bodyLimit}
              onChange={setBodyLimit}
              min={1}
              max={1024}
              disabled={gate.denied}
            />
            <p className="text-xs text-muted-foreground">{t('waf.settings.bodyLimitHelp')}</p>
          </div>
        </div>
        <div className="flex justify-end">
          <Button
            permission={INGRESS_PERM.WAF_MANAGE}
            disabled={!dirty || save.isPending}
            onClick={() =>
              save.mutate({ paranoiaLevel: paranoia, inboundThreshold: threshold, requestBodyLimitMiB: bodyLimit })
            }
          >
            {t('waf.settings.save')}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
