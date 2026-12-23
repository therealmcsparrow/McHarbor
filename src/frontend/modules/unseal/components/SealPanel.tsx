// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { CardSkeleton } from '@resources/components/ui/Skeleton';
import { useSealConfig, type AutoUnsealKey, type SealNode } from '../hooks/useSeal';
import { AutoUnsealCard } from './AutoUnsealCard';
import { EnableSealDialog } from './EnableSealDialog';
import { ChangePassphraseDialog, DisableSealDialog, ResetCredentialsDialog, SealNowDialog } from './SealActionDialogs';
import type { SealAccess } from './SealFields';
import { CreateAutoUnsealDialog, RekeyDialog, ReshareDialog, RevokeAutoUnsealDialog } from './SealKeyDialogs';
import { SealSettingsDialog } from './SealSettingsDialog';
import { HandOverDialog, SealNodesCard } from './SealNodesCard';
import { SealStatusCard } from './SealStatusCard';
import { ShowOnceDialog } from '@resources/components/ShowOnceDialog';
import { StepUpDialog } from './StepUpDialog';

type Action =
  | 'enable'
  | 'disable'
  | 'passphrase'
  | 'seal'
  | 'reset'
  | 'settings'
  | 'reshare'
  | 'rekey'
  | 'auto'
  | 'revoke'
  | 'handover';

type Secret = { value: string; title: string; description: string };

/** Security → Management → Encryption panel of the vault seal: state, credentials, warnings and every change. */
export function SealPanel() {
  const { t } = useTranslation('unseal');
  const { data: config, isPending, isError, error, refetch, isFetching } = useSealConfig();
  const [stepUpUntil, setStepUpUntil] = useState(0);
  const [pending, setPending] = useState<Action | null>(null);
  const [openAction, setOpenAction] = useState<Action | null>(null);
  // Shown one at a time, so each share can be handed to its holder without the others on screen.
  const [secrets, setSecrets] = useState<Secret[]>([]);
  const [revoking, setRevoking] = useState<AutoUnsealKey | null>(null);
  const [handOverTo, setHandOverTo] = useState<SealNode | null>(null);
  const secret = secrets[0];

  // Every change needs a live step-up window for seal.manage; one opened here lasts five minutes.
  const run = (action: Action) => {
    if (Date.now() < stepUpUntil) {
      setOpenAction(action);
    } else {
      setPending(action);
    }
  };
  const closeDialog = (next: boolean) => {
    if (!next) setOpenAction(null);
  };
  const showOnce = (made: { recoveryKey?: string; shares?: string[]; autoUnsealKeys?: AutoUnsealKey[] }) => {
    const list: Secret[] = [];
    if (made.recoveryKey) {
      list.push({
        value: made.recoveryKey,
        title: t('showOnce.recoveryTitle'),
        description: t('showOnce.recoveryDescription'),
      });
    }
    made.shares?.forEach((value, i) =>
      list.push({
        value,
        title: t('showOnce.shareTitle', { number: i + 1, count: made.shares?.length }),
        description: t('showOnce.shareDescription'),
      }),
    );
    made.autoUnsealKeys?.forEach((key) =>
      list.push({
        value: (key.fileContent ?? '').trim(),
        title: t('showOnce.autoTitle', { label: key.label }),
        description: t('showOnce.autoDescription'),
      }),
    );
    setSecrets(list);
  };
  const access: SealAccess = {
    mode: config?.mode === 'shamir' ? 'shamir' : 'passphrase',
    need: config?.shareThreshold ?? 0,
  };

  return (
    <div className="space-y-6">
      <header className="space-y-1">
        <h2 className="text-base font-semibold text-foreground">{t('panel.title')}</h2>
        <p className="text-sm text-muted-foreground">{t('panel.intro')}</p>
      </header>
      {isPending && <CardSkeleton lines={4} />}
      {isError && (
        <ErrorState
          variant="card"
          title={t('panel.loadFailed')}
          error={error}
          onRetry={() => void refetch()}
          retrying={isFetching}
        />
      )}
      {config && (
        <>
          <SealStatusCard config={config} />
          <div className="flex flex-wrap gap-2">
            {!config.enabled && (
              <Button permission={PERM.SEAL_MANAGE} onClick={() => run('enable')}>
                {t('actions.enable')}
              </Button>
            )}
            {config.enabled && config.state === 'unsealed' && (
              <>
                {access.mode === 'passphrase' && (
                  <Button variant="outline" permission={PERM.SEAL_MANAGE} onClick={() => run('passphrase')}>
                    {t('actions.passphrase')}
                  </Button>
                )}
                <Button variant="outline" permission={PERM.SEAL_MANAGE} onClick={() => run('reshare')}>
                  {t('actions.reshare')}
                </Button>
                <Button variant="outline" permission={PERM.SEAL_MANAGE} onClick={() => run('seal')}>
                  {t('actions.sealNow')}
                </Button>
                {config.settings.resetWithoutPassphrase === 'allowed' && (
                  <Button variant="outline" permission={PERM.SEAL_MANAGE} onClick={() => run('reset')}>
                    {t('actions.reset')}
                  </Button>
                )}
                <Button variant="outline" permission={PERM.SEAL_MANAGE} onClick={() => run('rekey')}>
                  {t('actions.rekey')}
                </Button>
                <Button variant="destructive" permission={PERM.SEAL_MANAGE} onClick={() => run('disable')}>
                  {t('actions.disable')}
                </Button>
              </>
            )}
            <Button variant="ghost" permission={PERM.SEAL_MANAGE} onClick={() => run('settings')}>
              {t('actions.settings')}
            </Button>
          </div>

          {config.enabled && config.nodes.length > 0 && (
            <SealNodesCard
              nodes={config.nodes}
              canHandOver={config.state === 'unsealed' && config.settings.peerHandover === 'pairing'}
              onHandOver={(node) => {
                setHandOverTo(node);
                run('handover');
              }}
            />
          )}
          {config.enabled && (
            <AutoUnsealCard
              keys={config.autoUnsealKeys}
              canAdd={config.state === 'unsealed'}
              onAdd={() => run('auto')}
              onRevoke={(key) => {
                setRevoking(key);
                run('revoke');
              }}
            />
          )}

          <EnableSealDialog open={openAction === 'enable'} onOpenChange={closeDialog} onSuccess={showOnce} />
          <SealNowDialog open={openAction === 'seal'} onOpenChange={closeDialog} />
          <ChangePassphraseDialog open={openAction === 'passphrase'} onOpenChange={closeDialog} />
          <ResetCredentialsDialog open={openAction === 'reset'} onOpenChange={closeDialog} onSuccess={showOnce} />
          <ReshareDialog
            open={openAction === 'reshare'}
            onOpenChange={closeDialog}
            onSuccess={showOnce}
            access={access}
          />
          <RekeyDialog open={openAction === 'rekey'} onOpenChange={closeDialog} onSuccess={showOnce} access={access} />
          <CreateAutoUnsealDialog
            open={openAction === 'auto'}
            onOpenChange={closeDialog}
            onSuccess={(key) => showOnce({ autoUnsealKeys: [key] })}
            access={access}
          />
          <HandOverDialog node={openAction === 'handover' ? handOverTo : null} onOpenChange={closeDialog} />
          <RevokeAutoUnsealDialog target={openAction === 'revoke' ? revoking : null} onOpenChange={closeDialog} />
          <DisableSealDialog
            access={access}
            open={openAction === 'disable'}
            onOpenChange={closeDialog}
            onSuccess={(res) => {
              if (res.masterKey) {
                setSecrets([
                  {
                    value: res.masterKey,
                    title: t('showOnce.masterTitle'),
                    description: t('showOnce.masterDescription'),
                  },
                ]);
              }
            }}
          />
          {openAction === 'settings' && (
            <SealSettingsDialog
              open
              onOpenChange={closeDialog}
              current={config.settings}
              needsCredential={config.enabled}
              access={access}
            />
          )}
        </>
      )}
      <StepUpDialog
        open={pending !== null}
        onOpenChange={(next) => {
          if (!next) setPending(null);
        }}
        onConfirmed={(expiresAt) => {
          setStepUpUntil(expiresAt);
          setOpenAction(pending);
          setPending(null);
        }}
      />
      <ShowOnceDialog
        secret={secret?.value ?? null}
        title={secret?.title ?? ''}
        description={secret?.description ?? ''}
        onDone={() => setSecrets((list) => list.slice(1))}
      />
    </div>
  );
}
