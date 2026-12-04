// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { IconDownload } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { useInstallPrompt } from '@core/pwa/installPrompt';
import { Button } from '@resources/components/ui/Button';

/** Renders only where the browser offered an install prompt, which is Chromium only; other browsers follow the written steps. */
export function InstallButton() {
  const { t } = useTranslation('oncall');
  const { canInstall, install } = useInstallPrompt();
  if (!canInstall) return null;
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm text-muted-foreground">{t('install.buttonHelp')}</p>
      <Button className="min-h-12" onClick={() => void install()}>
        <IconDownload className="size-5" aria-hidden="true" />
        {t('install.button')}
      </Button>
    </div>
  );
}
