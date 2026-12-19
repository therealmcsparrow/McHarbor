// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { IconTruckDelivery } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@resources/components/ui/Card';

/** MoveHostCard is the environment overview's entry point to "Move to another host". */
export function MoveHostCard({ envId }: { envId: string }) {
  const { t } = useTranslation('envmigrate');
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <IconTruckDelivery className="size-4" aria-hidden="true" />
          {t('card.title')}
        </CardTitle>
        <CardDescription>{t('card.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Button asChild variant="outline" size="sm">
          <Link to={`/environments/${encodeURIComponent(envId)}/migrate`}>{t('card.open')}</Link>
        </Button>
      </CardContent>
    </Card>
  );
}
