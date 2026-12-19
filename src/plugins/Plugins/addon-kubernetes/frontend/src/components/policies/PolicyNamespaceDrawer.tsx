// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import type { NamespacePolicy, PodViolation, PssLevel } from '../../policy-types';

type Props = {
  ns: NamespacePolicy | null;
  target: PssLevel;
  onOpenChange: (open: boolean) => void;
};

function ViolationList({ violations }: { violations: PodViolation[] }) {
  const { t } = useTranslation('kubernetes');
  if (violations.length === 0) return <p className="text-sm text-muted-foreground">{t('policies.drawer.noViolations')}</p>;
  return (
    <ul className="flex flex-col divide-y divide-border rounded-md border border-border">
      {violations.map((v) => (
        <li key={v.pod} className="flex flex-col gap-1 p-2 text-sm">
          <span className="font-medium">{v.pod}</span>
          <ul className="list-disc pl-5 text-xs text-muted-foreground">
            {v.checks.map((c) => (
              <li key={`${c.reason}|${c.detail ?? ''}`} className="break-words">
                {c.detail ? `${c.reason} (${c.detail})` : c.reason}
              </li>
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}

/** The failing pods and checks of one namespace, at its enforced level and at the target. */
export function PolicyNamespaceDrawer({ ns, target, onOpenChange }: Props) {
  const { t } = useTranslation('kubernetes');
  return (
    <Dialog open={Boolean(ns)} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t('policies.drawer.title', { namespace: ns?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('policies.drawer.description')}</DialogDescription>
        </DialogHeader>
        {ns && (
          <DialogBody className="flex max-h-[70vh] flex-col gap-4 overflow-y-auto">
            <p className="text-sm">{t('policies.drawer.strictest', { level: t(`policies.levels.${ns.level}`) })}</p>
            {(ns.state === 'failed' || ns.state === 'applying') && (
              <Alert variant="destructive" description={t(`policies.stateHint.${ns.state}`)} />
            )}
            {ns.drift.length > 0 && (
              <Alert variant="warning" description={t('policies.drawer.drift', { items: ns.drift.join(', ') })} />
            )}
            {ns.currentLevel !== 'privileged' && (
              <section className="flex flex-col gap-2">
                <h3 className="text-sm font-medium">
                  {t('policies.drawer.current', { level: t(`policies.levels.${ns.currentLevel}`) })}
                </h3>
                <ViolationList violations={ns.currentViolations} />
              </section>
            )}
            <section className="flex flex-col gap-2">
              <h3 className="text-sm font-medium">{t('policies.drawer.target', { level: t(`policies.levels.${target}`) })}</h3>
              <ViolationList violations={ns.targetViolations} />
            </section>
          </DialogBody>
        )}
      </DialogContent>
    </Dialog>
  );
}
