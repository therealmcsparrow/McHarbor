// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { ShowOnceDialog } from '@resources/components/ShowOnceDialog';
import { Alert } from '@resources/components/ui/Alert';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { blockKeyFor } from '../hooks/encryptionBlock';
import type { EncryptionStatus, MasterChange } from '../hooks/useEncryption';
import { CancelMasterKeyDialog, ChangeMasterKeyDialog } from './MasterKeyDialogs';

const BLOCKED_ID = 'encryption-master-blocked';

/** Where the operator puts the new key, by where the current one comes from. */
function placeKey(source: string) {
  if (source === 'env') return 'masterKey.place.env' as const;
  if (source === 'file') return 'masterKey.place.file' as const;
  return 'masterKey.place.datadir' as const;
}

function PendingChange({ change, source, onCancel }: { change: MasterChange; source: string; onCancel: () => void }) {
  const { t } = useTranslation('encryption');
  const started = change.nodes.some((node) => node.done);
  return (
    <Alert variant="warning" title={t(started ? 'masterKey.followTitle' : 'masterKey.waitingTitle')}>
      <ol className="list-decimal space-y-1 pl-5">
        <li>{t(placeKey(source))}</li>
        <li>{t(change.nodes.length > 1 ? 'masterKey.restartAll' : 'masterKey.restart')}</li>
        <li>{t('masterKey.keepOld')}</li>
      </ol>
      {change.nodes.length > 1 && (
        <ul className="mt-3 space-y-1">
          {change.nodes.map((node) => (
            <li key={node.id} className="flex flex-wrap items-center gap-2">
              <span className="break-all">{node.name || node.id}</span>
              <Badge variant={node.done ? 'success' : 'warning'}>
                {node.done ? t('masterKey.nodeNew') : t('masterKey.nodeOld')}
              </Badge>
            </li>
          ))}
        </ul>
      )}
      {!started && (
        <Button size="sm" variant="outline" className="mt-3" permission={PERM.ENCRYPTION_ROTATE} onClick={onCancel}>
          {t('masterKey.cancel')}
        </Button>
      )}
    </Alert>
  );
}

/** Changes the master key while the vault seal is off; with the seal on, the seal's own panel does it. */
export function MasterKeyCard({ enc }: { enc: EncryptionStatus }) {
  const { t } = useTranslation('encryption');
  const [dialog, setDialog] = useState<'change' | 'cancel' | null>(null);
  const [newKey, setNewKey] = useState<string | null>(null);
  const change = enc.masterChange;
  if (!change?.supported) return null;
  const blockKey = blockKeyFor(enc) ?? (enc.previousMaster.needed ? ('blocked.previousNeeded' as const) : null);
  const setOpen = (kind: 'change' | 'cancel') => (next: boolean) => setDialog(next ? kind : null);
  return (
    <section aria-labelledby="encryption-master-title" className="space-y-3">
      <h3 id="encryption-master-title" className="text-sm font-semibold text-foreground">
        {t('masterKey.title')}
      </h3>
      {change.pending ? (
        <PendingChange change={change} source={enc.masterSource} onCancel={() => setDialog('cancel')} />
      ) : (
        <>
          <p className="text-sm text-muted-foreground">
            {t(change.live ? 'masterKey.introLive' : 'masterKey.introPrepared')}
          </p>
          {blockKey && (
            <p id={BLOCKED_ID} className="text-sm text-muted-foreground">
              {t(blockKey)}
            </p>
          )}
          <Button
            size="sm"
            variant="outline"
            permission={PERM.ENCRYPTION_ROTATE}
            disabled={blockKey !== null}
            aria-describedby={blockKey ? BLOCKED_ID : undefined}
            onClick={() => setDialog('change')}
          >
            {t('masterKey.change')}
          </Button>
        </>
      )}
      <ChangeMasterKeyDialog
        open={dialog === 'change'}
        onOpenChange={setOpen('change')}
        change={change}
        onKey={setNewKey}
      />
      <CancelMasterKeyDialog open={dialog === 'cancel'} onOpenChange={setOpen('cancel')} />
      <ShowOnceDialog
        secret={newKey}
        title={t('masterKey.showTitle')}
        description={t('masterKey.showDescription')}
        onDone={() => setNewKey(null)}
      />
    </section>
  );
}
