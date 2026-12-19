// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { IconCheck, IconFileText, IconKey, IconReplace } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { useEnvironmentStore } from '@resources/stores/environment';
import { PERM } from '@core/auth/permissionKeys';
import type { LeakFinding } from '../hooks/useLeakscan';
import { logLink, rotateLink } from '../leakLinks';

export type FindingActions = {
  onAcknowledge: (finding: LeakFinding) => void;
  onReplace: (finding: LeakFinding) => void;
};

/** Rotate opens the vault's rotation dialog for the secret, which shows what the new value reaches. */
export function FindingRowActions({ finding, actions }: { finding: LeakFinding; actions: FindingActions }) {
  const { t } = useTranslation('leakscan');
  const navigate = useNavigate();
  const setEnvironment = useEnvironmentStore((s) => s.setCurrentId);
  const env = finding.environmentId || undefined;
  return (
    <div className="flex justify-end gap-1">
      {finding.kind === 'container_logs' && (
        <Button
          permission={PERM.CONTAINERS_VIEW}
          permissionEnvironmentId={env}
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.openLog')}
          onClick={() => {
            // The viewer reads the selected environment, so land in the finding's.
            if (finding.environmentId) setEnvironment(finding.environmentId);
            void navigate(logLink(finding));
          }}
        >
          <IconFileText className="size-4" aria-hidden="true" />
        </Button>
      )}
      {finding.secretId && (
        <Button
          permission={PERM.SECRETS_MANAGE}
          permissionEnvironmentId={env}
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.rotate')}
          onClick={() => void navigate(rotateLink(finding.secretId))}
        >
          <IconKey className="size-4" aria-hidden="true" />
        </Button>
      )}
      {/* Not for an old value: a reference would switch the stack to the current value silently. */}
      {finding.kind === 'stack_env' &&
        finding.class === 'leak' &&
        finding.secretId &&
        finding.status !== 'resolved' && (
          <Button
            permission={PERM.STACKS_MANAGE}
            permissionEnvironmentId={env}
            variant="ghost"
            size="icon-sm"
            aria-label={t('actions.replace')}
            onClick={() => actions.onReplace(finding)}
          >
            <IconReplace className="size-4" aria-hidden="true" />
          </Button>
        )}
      {finding.status === 'open' && (
        <Button
          permission={PERM.LEAKSCAN_MANAGE}
          variant="ghost"
          size="icon-sm"
          aria-label={t('actions.acknowledge')}
          onClick={() => actions.onAcknowledge(finding)}
        >
          <IconCheck className="size-4" aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}
