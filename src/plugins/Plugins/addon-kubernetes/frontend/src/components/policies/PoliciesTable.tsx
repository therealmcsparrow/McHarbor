// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconArrowBackUp, IconListDetails, IconShieldPlus } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { KUBE_PERM } from '../../permissions';
import type { NamespacePolicy, PodViolation, PssLabels } from '../../policy-types';

const KNOWN_LEVELS = new Set(['privileged', 'baseline', 'restricted']);

type Props = {
  namespaces: NamespacePolicy[];
  onDetails: (namespace: string) => void;
  onApply: (namespace: string) => void;
  onRevert: (namespace: string) => void;
};

export function PoliciesTable({ namespaces, onDetails, onApply, onRevert }: Props) {
  const { t } = useTranslation('kubernetes');
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t('policies.columns.namespace')}</TableHead>
          <TableHead>{t('policies.columns.pss')}</TableHead>
          <TableHead>{t('policies.columns.current')}</TableHead>
          <TableHead>{t('policies.columns.target')}</TableHead>
          <TableHead>{t('policies.columns.ingress')}</TableHead>
          <TableHead>{t('policies.columns.egress')}</TableHead>
          <TableHead>{t('policies.columns.packs')}</TableHead>
          <TableHead>{t('policies.columns.drift')}</TableHead>
          <TableHead className="text-right">{t('policies.columns.actions')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {namespaces.map((ns) => (
          <PolicyRow key={ns.name} ns={ns} onDetails={onDetails} onApply={onApply} onRevert={onRevert} />
        ))}
      </TableBody>
    </Table>
  );
}

function LabelTrio({ labels }: { labels: PssLabels }) {
  const { t } = useTranslation('kubernetes');
  // A label value outside the three levels is shown as the cluster has it.
  const show = (level?: string) => {
    if (!level) return t('policies.labels.notSet');
    return KNOWN_LEVELS.has(level) ? t(`policies.levels.${level}`) : level;
  };
  return (
    <span className="text-xs">
      {show(labels.enforce)} / {show(labels.audit)} / {show(labels.warn)}
    </span>
  );
}

function ViolationCount({ violations }: { violations: PodViolation[] }) {
  const { t } = useTranslation('kubernetes');
  if (violations.length === 0) return <Badge variant="success">{t('policies.violations.none')}</Badge>;
  return <Badge variant="warning">{t('policies.violations.count', { count: violations.length })}</Badge>;
}

function CoverageBadge({ covered }: { covered: boolean }) {
  const { t } = useTranslation('kubernetes');
  return covered ? (
    <Badge variant="success">{t('policies.coverage.covered')}</Badge>
  ) : (
    <Badge variant="secondary">{t('policies.coverage.open')}</Badge>
  );
}

function PolicyRow({ ns, onDetails, onApply, onRevert }: { ns: NamespacePolicy } & Omit<Props, 'namespaces'>) {
  const { t } = useTranslation('kubernetes');
  return (
    <TableRow>
      <TableCell className="font-medium">
        <div className="flex flex-wrap items-center gap-2">
          <span>{ns.name}</span>
          {ns.system && <Badge variant="secondary">{t('policies.status.system')}</Badge>}
        </div>
      </TableCell>
      <TableCell>
        <LabelTrio labels={ns.labels} />
      </TableCell>
      <TableCell>
        <ViolationCount violations={ns.currentViolations} />
      </TableCell>
      <TableCell>
        <ViolationCount violations={ns.targetViolations} />
      </TableCell>
      <TableCell>
        <CoverageBadge covered={ns.coverage.ingressDefaultDeny} />
      </TableCell>
      <TableCell>
        <CoverageBadge covered={ns.coverage.egressDefaultDeny} />
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {ns.packs.map((pack) => (
            <Badge key={pack} variant="outline">
              {t(`policies.packs.${pack}.name`)}
            </Badge>
          ))}
        </div>
      </TableCell>
      <TableCell>
        {ns.packs.length > 0 &&
          (ns.state === 'applying' ? (
            <Badge variant="info">{t(`policies.state.${ns.state}`)}</Badge>
          ) : ns.state === 'failed' ? (
            <Badge variant="destructive">{t(`policies.state.${ns.state}`)}</Badge>
          ) : ns.drift.length > 0 ? (
            <Badge variant="warning">{t('policies.drift.drifted')}</Badge>
          ) : (
            <Badge variant="success">{t('policies.drift.none')}</Badge>
          ))}
      </TableCell>
      <TableCell>
        <div className="flex justify-end gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('policies.actions.details')}
            onClick={() => onDetails(ns.name)}
          >
            <IconListDetails className="size-4" />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('policies.actions.apply')}
            permission={KUBE_PERM.POLICY_MANAGE}
            onClick={() => onApply(ns.name)}
          >
            <IconShieldPlus className="size-4" />
          </Button>
          {ns.packs.length > 0 && (
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('policies.actions.revert')}
              permission={KUBE_PERM.POLICY_MANAGE}
              onClick={() => onRevert(ns.name)}
            >
              <IconArrowBackUp className="size-4" />
            </Button>
          )}
        </div>
      </TableCell>
    </TableRow>
  );
}
