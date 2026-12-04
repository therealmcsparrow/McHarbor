// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { IconDevices } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { InstallButton } from '../components/InstallButton';
import { InstallQr } from '../components/InstallQr';

type Guide = { title: string; steps: string[]; note?: string };

function isStandalone(): boolean {
  return (
    (typeof window.matchMedia === 'function' && window.matchMedia('(display-mode: standalone)').matches) ||
    (navigator as Navigator & { standalone?: boolean }).standalone === true
  );
}

export default function InstallPage() {
  const { t } = useTranslation('oncall');
  const guides: Guide[] = [
    {
      title: t('install.iosTitle'),
      steps: [t('install.iosStep1'), t('install.iosStep2'), t('install.iosStep3')],
      note: t('install.iosPush'),
    },
    {
      title: t('install.androidTitle'),
      steps: [t('install.androidStep1'), t('install.androidStep2'), t('install.androidStep3')],
    },
    {
      title: t('install.desktopTitle'),
      steps: [t('install.desktopStep1'), t('install.desktopStep2')],
    },
  ];

  return (
    <section aria-labelledby="oncall-install-title" className="flex flex-col gap-3">
      <h1 id="oncall-install-title" className="text-lg font-semibold">
        {t('install.title')}
      </h1>
      <p className="text-sm text-muted-foreground">{t('install.intro')}</p>
      {isStandalone() && <p className="text-sm font-medium text-success">{t('install.installed')}</p>}
      <div className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4">
        <h2 className="font-medium">{t('install.scanTitle')}</h2>
        <p className="text-sm text-muted-foreground">{t('install.scanHelp')}</p>
        <InstallQr url={window.location.origin} />
        <InstallButton />
      </div>
      {guides.map((guide) => (
        <div key={guide.title} className="flex flex-col gap-2 rounded-lg border border-border bg-card p-4">
          <h2 className="font-medium">{guide.title}</h2>
          <ol className="list-decimal space-y-1 pl-5 text-sm">
            {guide.steps.map((step) => (
              <li key={step}>{step}</li>
            ))}
          </ol>
          {guide.note && <p className="rounded-md bg-muted/40 p-2 text-xs text-muted-foreground">{guide.note}</p>}
        </div>
      ))}
      <p className="text-xs text-muted-foreground">{t('install.secureNote')}</p>
      <Button asChild variant="outline" className="min-h-12">
        <Link to="/oncall/instances">
          <IconDevices className="size-5" aria-hidden="true" />
          {t('install.instancesLink')}
        </Link>
      </Button>
    </section>
  );
}
