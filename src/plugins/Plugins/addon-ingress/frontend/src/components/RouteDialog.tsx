// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Textarea } from '@resources/components/ui/Textarea';
import { Switch } from '@resources/components/ui/Switch';
import { PasswordInput } from '@resources/components/ui/PasswordInput';
import { useSaveRoute } from '../hooks/useIngress';
import { INGRESS_PERM } from '../permissions';
import type { IngressRoute, RouteInput } from '../types';

const EXAMPLE_HOST = 'app.example.com';
const EXAMPLE_TARGET = 'web';
const EXAMPLE_PATH = '/api';

type Props = {
  route: IngressRoute | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

function draftOf(route: IngressRoute | null): RouteInput {
  return {
    host: route?.host ?? '',
    pathPrefix: route?.pathPrefix ?? '',
    stripPrefix: route?.stripPrefix ?? false,
    target: route?.target ?? '',
    port: route?.port ?? 80,
    redirectHttps: route?.redirectHttps ?? true,
    authUser: route?.authUser ?? '',
    // The API never returns the password; sending it empty keeps the stored bcrypt hash.
    password: '',
    clearAuth: false,
    allowIps: route?.allowIps ?? [],
  };
}

export function RouteDialog({ route, open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <RouteForm key={route?.id ?? 'new'} route={route} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

function RouteForm({ route, onDone }: { route: IngressRoute | null; onDone: () => void }) {
  const { t } = useTranslation('ingress');
  const save = useSaveRoute();
  const [draft, setDraft] = useState<RouteInput>(() => draftOf(route));
  const [ipText, setIpText] = useState((route?.allowIps ?? []).join('\n'));
  const set = <K extends keyof RouteInput>(key: K, value: RouteInput[K]) => setDraft((d) => ({ ...d, [key]: value }));
  const editing = route !== null;

  const submit = () => {
    const allowIps = ipText.split(/[\s,]+/).filter(Boolean);
    save.mutate({ id: route?.id, input: { ...draft, allowIps } }, { onSuccess: onDone });
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{editing ? t('route.editTitle') : t('route.createTitle')}</DialogTitle>
        <DialogDescription>{t('route.description')}</DialogDescription>
      </DialogHeader>
      <div className="grid gap-4">
        <div className="grid gap-1.5">
          <Label htmlFor="ingress-host">{t('route.host')}</Label>
          <Input
            id="ingress-host"
            value={draft.host}
            placeholder={EXAMPLE_HOST}
            onChange={(e) => set('host', e.target.value)}
          />
          <p className="text-xs text-muted-foreground">{t('route.hostHelp')}</p>
        </div>
        <div className="grid grid-cols-[1fr_8rem] gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="ingress-target">{t('route.target')}</Label>
            <Input
              id="ingress-target"
              value={draft.target}
              placeholder={EXAMPLE_TARGET}
              onChange={(e) => set('target', e.target.value)}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="ingress-port">{t('route.port')}</Label>
            <NumberInput id="ingress-port" min={1} max={65535} value={draft.port} onChange={(v) => set('port', v)} />
          </div>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="ingress-path">{t('route.path')}</Label>
          <Input
            id="ingress-path"
            value={draft.pathPrefix}
            placeholder={EXAMPLE_PATH}
            onChange={(e) => set('pathPrefix', e.target.value)}
          />
        </div>
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor="ingress-strip">{t('route.strip')}</Label>
          <Switch id="ingress-strip" checked={draft.stripPrefix} onCheckedChange={(v) => set('stripPrefix', v)} />
        </div>
        <div className="flex items-center justify-between gap-3">
          <Label htmlFor="ingress-redirect">{t('route.redirect')}</Label>
          <Switch
            id="ingress-redirect"
            checked={draft.redirectHttps}
            onCheckedChange={(v) => set('redirectHttps', v)}
          />
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="ingress-user">{t('route.authUser')}</Label>
            <Input
              id="ingress-user"
              value={draft.authUser}
              autoComplete="off"
              onChange={(e) => set('authUser', e.target.value)}
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="ingress-password">{t('route.password')}</Label>
            <PasswordInput
              id="ingress-password"
              value={draft.password}
              autoComplete="new-password"
              placeholder={route?.hasAuth ? t('route.passwordKept') : ''}
              onChange={(e) => set('password', e.target.value)}
            />
          </div>
        </div>
        {route?.hasAuth && (
          <div className="flex items-center justify-between gap-3">
            <Label htmlFor="ingress-clear-auth">{t('route.clearAuth')}</Label>
            <Switch id="ingress-clear-auth" checked={draft.clearAuth} onCheckedChange={(v) => set('clearAuth', v)} />
          </div>
        )}
        <div className="grid gap-1.5">
          <Label htmlFor="ingress-ips">{t('route.allowIps')}</Label>
          <Textarea
            id="ingress-ips"
            value={ipText}
            placeholder="10.0.0.0/8"
            onChange={(e) => setIpText(e.target.value)}
          />
          <p className="text-xs text-muted-foreground">{t('route.allowIpsHelp')}</p>
        </div>
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button permission={INGRESS_PERM.MANAGE} disabled={save.isPending} onClick={submit}>
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </>
  );
}
