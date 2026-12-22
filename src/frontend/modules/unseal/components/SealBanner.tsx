// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { IconLock } from '@tabler/icons-react';
import { Alert } from '@resources/components/ui/Alert';
import { Button } from '@resources/components/ui/Button';
import { useSealStatus } from '../hooks/useSeal';

export function SealBanner() {
  const { t } = useTranslation('unseal');
  const navigate = useNavigate();
  const { data } = useSealStatus();
  if (!data?.sealed) return null;

  return (
    <Alert
      variant="warning"
      className="mx-4 mt-3"
      icon={<IconLock className="size-4 shrink-0" aria-hidden="true" />}
      title={t('banner.title')}
      description={t('banner.description')}
      action={
        <Button size="sm" variant="outline" onClick={() => void navigate('/unseal')}>
          {t('banner.unseal')}
        </Button>
      }
    />
  );
}
