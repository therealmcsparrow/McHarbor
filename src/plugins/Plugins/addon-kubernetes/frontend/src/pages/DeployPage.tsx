// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { PageHeader } from '@resources/layout/PageHeader';
import { ClusterSelect } from '../components/ClusterSelect';
import { DataRootCard } from '../components/deploy/DataRootCard';
import { DeployTemplateForm } from '../components/deploy/DeployTemplateForm';

export function DeployPage() {
  const { t } = useTranslation('kubernetes');
  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-4">
      <PageHeader title={t('deploy.title')} description={t('deploy.description')} actions={<ClusterSelect />} />
      <div className="flex min-h-0 flex-col gap-4 overflow-y-auto">
        <DataRootCard />
        <DeployTemplateForm />
      </div>
    </div>
  );
}
