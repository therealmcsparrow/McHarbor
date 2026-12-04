// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { StatusError } from '@resources/components/ui/StatusError';
import { PERM } from '@core/auth/permissionKeys';
import {
  useHostnameDnsCheck,
  useHostnameSupport,
  useSetStatusPageHostname,
  useStatusPageHostname,
  type DnsCheck,
  type HostnameStatus,
  type StatusPage,
} from '../hooks/useStatusPages';
import { RemoveStatusPageHostnameDialog } from './RemoveStatusPageHostnameDialog';

type HostnameDialogProps = { page: StatusPage | null; onClose: () => void };

const statusVariant = { pending: 'secondary', active: 'success', failed: 'destructive' } as const;

export function StatusPageHostnameDialog({ page, onClose }: HostnameDialogProps) {
  return (
    <Dialog open={page !== null} onOpenChange={(next) => !next && onClose()}>
      {page && <HostnameBody key={page.id} page={page} onClose={onClose} />}
    </Dialog>
  );
}

function HostnameBody({ page, onClose }: { page: StatusPage; onClose: () => void }) {
  const { t } = useTranslation('statuspages');
  const support = useHostnameSupport();
  const live = useStatusPageHostname(page.id, page.customHostname !== '');
  const set = useSetStatusPageHostname();
  const current = live.data ?? page;
  const [hostname, setHostname] = useState(page.customHostname);
  const [removing, setRemoving] = useState(false);
  const [checked, setChecked] = useState<string | null>(null);
  const dns = useHostnameDnsCheck(checked);
  const typed = hostname.trim().toLowerCase().replace(/\.$/, '');
  const available = support.data?.available === true;
  const provisioning: HostnameStatus | '' = current.hostnameStatus;

  return (
    <DialogContent className="max-w-xl">
      <DialogHeader>
        <DialogTitle>{t('hostname.title', { name: page.title })}</DialogTitle>
        <DialogDescription>{t('hostname.description')}</DialogDescription>
      </DialogHeader>
      <DialogBody className="space-y-4">
        {!support.isLoading && !available && (
          <p role="alert" className="rounded-md border border-border p-3 text-sm text-muted-foreground">
            {t('hostname.unavailable')}
          </p>
        )}
        <FormField label={t('hostname.field')} htmlFor="sp-hostname" description={t('hostname.help')}>
          <Input
            id="sp-hostname"
            value={hostname}
            maxLength={253}
            disabled={!available}
            onChange={(e) => setHostname(e.target.value)}
          />
        </FormField>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            variant="outline"
            size="sm"
            permission={PERM.STATUS_PAGES_MANAGE}
            disabled={!available || typed === '' || dns.isFetching}
            onClick={() => (typed === checked ? void dns.refetch() : setChecked(typed))}
          >
            {dns.isFetching ? t('hostname.dns.checking') : t('hostname.dns.check')}
          </Button>
          {/* A verdict for an earlier hostname stays cached; it is hidden once the input moves on. */}
          <DnsResult check={dns.isError || dns.data?.hostname !== typed ? undefined : dns.data} />
        </div>
        {current.customHostname !== '' && provisioning !== '' && (
          <div className="flex items-center gap-2 text-sm">
            <span className="text-muted-foreground">{t('hostname.current')}</span>
            <span className="font-mono text-xs text-foreground">{current.customHostname}</span>
            <Badge variant={statusVariant[provisioning]}>{t(`hostname.status.${provisioning}`)}</Badge>
            <StatusError error={current.hostnameDetail} />
          </div>
        )}
        {current.customHostname !== '' && !page.published && (
          <p className="text-xs text-muted-foreground">{t('hostname.unpublishedNote')}</p>
        )}
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t('actions.close', { ns: 'common' })}
        </Button>
        {page.customHostname !== '' && (
          <Button variant="destructive" permission={PERM.STATUS_PAGES_MANAGE} onClick={() => setRemoving(true)}>
            {t('hostname.remove')}
          </Button>
        )}
        <Button
          permission={PERM.STATUS_PAGES_MANAGE}
          disabled={!available || set.isPending || hostname.trim() === '' || hostname.trim() === page.customHostname}
          onClick={() => set.mutate({ id: page.id, hostname: hostname.trim() }, { onSuccess: onClose })}
        >
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
      <RemoveStatusPageHostnameDialog
        page={removing ? page : null}
        onOpenChange={(next) => !next && setRemoving(false)}
        onSuccess={onClose}
      />
    </DialogContent>
  );
}

function DnsResult({ check }: { check: DnsCheck | undefined }) {
  const { t } = useTranslation('statuspages');
  if (!check) return null;
  const params = { host: check.hostname, addresses: check.addresses.join(', ') };
  const key = check.status === 'resolved' && check.pointsHere ? 'resolvedHere' : check.status;
  const warn = check.status === 'unresolved' || check.status === 'private';
  return (
    <p role={warn ? 'alert' : 'status'} className={warn ? 'text-xs text-warning' : 'text-xs text-muted-foreground'}>
      {t(`hostname.dns.${key}`, params)}
    </p>
  );
}
