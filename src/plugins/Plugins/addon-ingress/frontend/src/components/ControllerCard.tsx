// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconArrowUp, IconPlayerPlay, IconRefresh, IconTrash } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { Button } from '@resources/components/ui/Button';
import { Checkbox } from '@resources/components/ui/Checkbox';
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
import { MutationConfirmDialog } from '@resources/components/ui/MutationConfirmDialog';
import { StatusError } from '@resources/components/ui/StatusError';
import {
  useInstallController,
  useReloadController,
  useUninstallController,
  useUpgradeController,
} from '../hooks/useIngress';
import { INGRESS_PERM } from '../permissions';
import type { ControllerStatus } from '../types';

const EXAMPLE_EMAIL = 'ops@example.com';

export function ControllerCard({ status: controller }: { status: ControllerStatus }) {
  const { t } = useTranslation('ingress');
  const [installOpen, setInstallOpen] = useState(false);
  const [uninstallOpen, setUninstallOpen] = useState(false);
  const [email, setEmail] = useState(controller.acmeEmail);
  // Off by default: without purge the certificate volume survives the uninstall, so a
  // reinstall does not have to re-issue every certificate (Service.Uninstall).
  const [purge, setPurge] = useState(false);
  const install = useInstallController();
  const uninstall = useUninstallController();
  const reload = useReloadController();
  const upgrade = useUpgradeController();
  const [upgradeOpen, setUpgradeOpen] = useState(false);

  const stateKey = !controller.installed ? 'notInstalled' : controller.running ? 'running' : 'stopped';
  const variant = controller.running ? 'success' : controller.installed ? 'warning' : 'secondary';

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card px-4 py-3">
      <div className="flex flex-wrap items-center gap-3">
        <span className="font-medium text-foreground">{t('controller.title')}</span>
        <Badge variant={variant}>{t(`controller.state.${stateKey}`)}</Badge>
        <StatusError error={controller.lastError} title={t('controller.errorTitle')} />
        {controller.installed ? (
          <span className="text-xs text-muted-foreground">
            {t('controller.summary', { image: controller.image, network: controller.network })}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">{t('controller.intro')}</span>
        )}
      </div>
      <div className="flex items-center gap-2">
        {controller.installed ? (
          <>
            <Button
              variant="outline"
              size="sm"
              permission={INGRESS_PERM.MANAGE}
              disabled={reload.isPending}
              onClick={() => reload.mutate()}
            >
              <IconRefresh className="size-4" />
              {t('controller.reload')}
            </Button>
            {controller.upgradeAvailable && (
              <Button
                variant="outline"
                size="sm"
                title={t('controller.upgradeHint')}
                permission={INGRESS_PERM.MANAGE}
                onClick={() => setUpgradeOpen(true)}
              >
                <IconArrowUp className="size-4" />
                {t('controller.upgrade')}
              </Button>
            )}
            <Button variant="outline" size="sm" permission={INGRESS_PERM.DELETE} onClick={() => setUninstallOpen(true)}>
              <IconTrash className="size-4" />
              {t('controller.uninstall')}
            </Button>
          </>
        ) : (
          <Button size="sm" permission={INGRESS_PERM.MANAGE} onClick={() => setInstallOpen(true)}>
            <IconPlayerPlay className="size-4" />
            {t('controller.install')}
          </Button>
        )}
      </div>

      <Dialog open={installOpen} onOpenChange={setInstallOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('controller.installTitle')}</DialogTitle>
            <DialogDescription>{t('controller.installDescription')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-1.5">
            <Label htmlFor="ingress-email">{t('controller.email')}</Label>
            <Input
              id="ingress-email"
              type="email"
              value={email}
              placeholder={EXAMPLE_EMAIL}
              onChange={(e) => setEmail(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">{t('controller.emailHelp')}</p>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setInstallOpen(false)}>
              {t('actions.cancel', { ns: 'common' })}
            </Button>
            <Button
              permission={INGRESS_PERM.MANAGE}
              disabled={install.isPending}
              onClick={() => install.mutate(email.trim(), { onSuccess: () => setInstallOpen(false) })}
            >
              {t('controller.install')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <MutationConfirmDialog
        open={upgradeOpen}
        onOpenChange={setUpgradeOpen}
        title={t('controller.upgradeTitle')}
        description={t('controller.upgradeDescription')}
        confirmLabel={t('controller.upgrade')}
        permission={INGRESS_PERM.MANAGE}
        mutation={upgrade}
        variables={undefined}
        onSuccess={() => setUpgradeOpen(false)}
      />

      <MutationConfirmDialog
        open={uninstallOpen}
        onOpenChange={setUninstallOpen}
        title={t('controller.uninstallTitle')}
        description={t('controller.uninstallDescription')}
        confirmLabel={t('controller.uninstall')}
        permission={INGRESS_PERM.DELETE}
        mutation={uninstall}
        variables={purge}
        onSuccess={() => setUninstallOpen(false)}
      >
        <div className="flex items-center gap-2">
          <Checkbox id="ingress-purge" checked={purge} onCheckedChange={(v) => setPurge(v === true)} />
          <Label htmlFor="ingress-purge">{t('controller.purge')}</Label>
        </div>
      </MutationConfirmDialog>
    </div>
  );
}
