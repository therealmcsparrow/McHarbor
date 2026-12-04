// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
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
import { PERM } from '@core/auth/permissionKeys';
import { useGenerateBuildWebhook, type BuildDefinition } from '../hooks/useBuilds';

type BuildWebhookDialogProps = { definition: BuildDefinition | null; onClose: () => void };

/** The secret is shown once, straight from the mutation result, and never fetched again. */
export function BuildWebhookDialog({ definition, onClose }: BuildWebhookDialogProps) {
  const { t } = useTranslation('images');
  const generate = useGenerateBuildWebhook();
  const handleClose = () => {
    generate.reset();
    onClose();
  };
  const url = generate.data ? `${window.location.origin}${generate.data.path}` : '';

  return (
    <Dialog open={definition !== null} onOpenChange={(next) => !next && handleClose()}>
      {definition && (
        <DialogContent className="max-w-xl">
          <DialogHeader>
            <DialogTitle>{t('builds.webhook.title', { name: definition.name })}</DialogTitle>
            <DialogDescription>
              {definition.webhookConfigured ? t('builds.webhook.configured') : t('builds.webhook.notConfigured')}
            </DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-3">
            {generate.data ? (
              <>
                <p className="text-sm text-foreground">{t('builds.webhook.once')}</p>
                <dl className="space-y-2 text-xs">
                  <dt className="text-muted-foreground">{t('builds.webhook.url')}</dt>
                  <dd className="font-mono break-all text-foreground">{url}</dd>
                  <dt className="text-muted-foreground">{t('builds.webhook.secret')}</dt>
                  <dd className="font-mono break-all text-foreground">{generate.data.secret}</dd>
                </dl>
              </>
            ) : (
              <p className="text-sm text-muted-foreground">{t('builds.webhook.explain')}</p>
            )}
          </DialogBody>
          <DialogFooter>
            <Button variant="outline" onClick={handleClose}>
              {t('actions.close', { ns: 'common' })}
            </Button>
            {!generate.data && (
              <Button
                permission={PERM.BUILDS_MANAGE}
                disabled={generate.isPending}
                onClick={() => generate.mutate(definition.id)}
              >
                {definition.webhookConfigured ? t('builds.webhook.rotate') : t('builds.webhook.generate')}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      )}
    </Dialog>
  );
}
