// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { QRCodeSVG } from 'qrcode.react';
import { useTranslation } from 'react-i18next';

type InstallQrProps = { url: string };

/** Rendered locally, so the instance address never leaves the browser to be encoded. */
export function InstallQr({ url }: InstallQrProps) {
  const { t } = useTranslation('oncall');
  return (
    <div className="flex flex-col items-center gap-2">
      <div className="w-fit rounded-md border border-border p-3">
        {/* Fixed black on white, not theme tokens, so the dark theme never renders an inverted code. */}
        <QRCodeSVG
          value={url}
          size={176}
          bgColor="#ffffff"
          fgColor="#000000"
          level="M"
          title={t('install.qrAlt', { url })}
        />
      </div>
      <p className="text-xs text-muted-foreground">{t('install.instanceUrl')}</p>
      <code className="rounded-md bg-muted/40 px-2 py-1 text-sm break-all">{url}</code>
    </div>
  );
}
