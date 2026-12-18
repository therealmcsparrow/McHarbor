// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { formatDate } from '@resources/utils/format';
import { useAddWafExclusion } from '../hooks/useWaf';
import { INGRESS_PERM } from '../permissions';
import type { WafEvent, WafExclusionInput, WafTargetKind } from '../types';

const NAME_RE = /^[A-Za-z0-9_.-]{1,64}$/;
const TARGET_KINDS: WafTargetKind[] = ['args', 'header', 'cookie'];

type Props = {
  wafEvent: WafEvent | null;
  onOpenChange: (open: boolean) => void;
};

/** The usual way to fix a false positive: exclude the rule, or one parameter from it, on this route. */
export function WafEventDialog({ wafEvent, onOpenChange }: Props) {
  const { t } = useTranslation('ingress');
  const add = useAddWafExclusion();
  const [targetKind, setTargetKind] = useState<WafTargetKind>('args');
  const [paramName, setParamName] = useState('');
  const nameValid = NAME_RE.test(paramName);

  const exclude = (input: WafExclusionInput) => {
    if (!wafEvent) return;
    add.mutate({ routeId: wafEvent.routeId, input }, { onSuccess: () => onOpenChange(false) });
  };

  return (
    <Dialog open={Boolean(wafEvent)} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('waf.drawer.title', { rule: wafEvent?.ruleId ?? '' })}</DialogTitle>
          <DialogDescription>{wafEvent?.message ?? ''}</DialogDescription>
        </DialogHeader>
        {wafEvent && (
          <DialogBody className="flex flex-col gap-4">
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
              <dt className="text-muted-foreground">{t('waf.events.time')}</dt>
              <dd>{formatDate(wafEvent.at)}</dd>
              <dt className="text-muted-foreground">{t('waf.events.host')}</dt>
              <dd className="break-all">{wafEvent.host + wafEvent.path}</dd>
              <dt className="text-muted-foreground">{t('waf.events.action')}</dt>
              <dd>{t(wafEvent.action === 'blocked' ? 'waf.events.blocked' : 'waf.events.detected')}</dd>
              <dt className="text-muted-foreground">{t('waf.drawer.severity')}</dt>
              <dd>{wafEvent.severity}</dd>
              <dt className="text-muted-foreground">{t('waf.drawer.client')}</dt>
              <dd className="font-mono text-xs">{wafEvent.clientNet}</dd>
            </dl>
            {!wafEvent.routeId ? (
              <p className="text-sm text-muted-foreground">{t('waf.drawer.noRoute')}</p>
            ) : (
              <>
                <Button
                  variant="outline"
                  permission={INGRESS_PERM.WAF_MANAGE}
                  disabled={add.isPending}
                  onClick={() => exclude({ kind: 'rule', ruleId: wafEvent.ruleId })}
                >
                  {t('waf.drawer.excludeRule')}
                </Button>
                <div className="grid gap-2 sm:grid-cols-[10rem_1fr_auto] sm:items-end">
                  <div className="flex flex-col gap-1.5">
                    <Label>{t('waf.drawer.paramKind')}</Label>
                    <Select
                      ariaLabel={t('waf.drawer.paramKind')}
                      value={targetKind}
                      onChange={(v) => setTargetKind(v as WafTargetKind)}
                      searchable={false}
                      options={TARGET_KINDS.map((k) => ({ value: k, label: t(`waf.exclusion.kind.${k}`) }))}
                    />
                  </div>
                  <div className="flex flex-col gap-1.5">
                    <Label htmlFor="waf-exclude-name">{t('waf.drawer.paramName')}</Label>
                    <Input id="waf-exclude-name" value={paramName} onChange={(e) => setParamName(e.target.value)} />
                  </div>
                  <Button
                    permission={INGRESS_PERM.WAF_MANAGE}
                    disabled={!nameValid || add.isPending}
                    onClick={() =>
                      exclude({ kind: 'target', ruleId: wafEvent.ruleId, targetKind, targetName: paramName })
                    }
                  >
                    {t('waf.drawer.excludeParam')}
                  </Button>
                </div>
                <p className="text-xs text-muted-foreground">{t('waf.drawer.paramHelp')}</p>
              </>
            )}
          </DialogBody>
        )}
      </DialogContent>
    </Dialog>
  );
}
