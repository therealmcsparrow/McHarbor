// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Badge } from '@resources/components/ui/Badge';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { Spinner } from '@resources/components/ui/Spinner';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@resources/components/ui/Tabs';
import { useSecretImpact, useSecretReferences } from '@resources/hooks/useSecrets';
import { formatDate } from '@resources/utils/format';
import { kindLabel } from '@resources/utils/secret-kind';
import type { Secret } from '../types';
import { SecretReferenceList, isLinkReference } from './SecretReferenceList';
import { LiveReferenceList } from './LiveReferenceList';
import { MoveReviewNotice } from './MoveReviewNotice';
import { SecretLeaksTab } from './SecretLeaksTab';
import { SecretPolicyTab } from './SecretPolicyTab';
import { SecretVersionsTab } from './SecretVersionsTab';

type SecretDetailSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  secret: Secret | null;
};

/** A secret's metadata, its version history and, on the Used by tab, everything that uses it with a link to each. */
export function SecretDetailSheet({ open: isOpen, onOpenChange, secret }: SecretDetailSheetProps) {
  const { t } = useTranslation('secrets');
  const id = isOpen ? (secret?.id ?? null) : null;
  const { data: references = [], isLoading: refsLoading } = useSecretReferences(id);
  const { data: impact, isLoading: impactLoading } = useSecretImpact(id);
  const links = references.filter(isLinkReference);
  const resources = (impact?.resources ?? []).filter((r) => !r.resourceType.startsWith('link:'));

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle className="font-mono">{secret?.name ?? ''}</DialogTitle>
          <DialogDescription>{secret?.description || t('vaultUx.detail.noDescription')}</DialogDescription>
        </DialogHeader>
        <Tabs defaultValue="overview">
          <TabsList>
            <TabsTrigger value="overview">{t('vaultUx.detail.overview')}</TabsTrigger>
            <TabsTrigger value="versions">{t('vaultUx.detail.versions')}</TabsTrigger>
            <TabsTrigger value="usedBy">{t('vaultUx.detail.usedBy')}</TabsTrigger>
            <TabsTrigger value="leaks">{t('vaultUx.detail.leaks')}</TabsTrigger>
            <TabsTrigger value="policy">{t('policy.tab')}</TabsTrigger>
          </TabsList>
          <TabsContent value="policy">{secret && isOpen && <SecretPolicyTab secret={secret} />}</TabsContent>
          <TabsContent value="overview">
            {secret && (
              <dl className="grid grid-cols-[10rem_1fr] gap-x-4 gap-y-2 text-sm">
                <dt className="text-muted-foreground">{t('columns.kind')}</dt>
                <dd>{kindLabel(t, secret.kind)}</dd>
                <dt className="text-muted-foreground">{t('columns.scope')}</dt>
                <dd>
                  {t(`scope.${secret.scope}`)}
                  {secret.environmentName ? ` · ${secret.environmentName}` : ''}
                  {secret.stackName ? ` · ${secret.stackName}` : ''}
                </dd>
                <dt className="text-muted-foreground">{t('columns.version')}</dt>
                <dd>{secret.version}</dd>
                <dt className="text-muted-foreground">{t('columns.lastUsed')}</dt>
                <dd className="flex items-center gap-2">
                  {secret.lastUsedAt ? formatDate(secret.lastUsedAt) : t('vaultUx.detail.never')}
                  {secret.unused && <Badge variant="outline">{t('vaultUx.unused.badge')}</Badge>}
                </dd>
              </dl>
            )}
          </TabsContent>
          <TabsContent value="versions">{secret && isOpen && <SecretVersionsTab secret={secret} />}</TabsContent>
          <TabsContent value="usedBy" className="space-y-3">
            <MoveReviewNotice secretId={id} />
            {refsLoading || impactLoading ? (
              <div className="flex justify-center py-4">
                <Spinner />
              </div>
            ) : links.length === 0 && resources.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('delete.notReferenced')}</p>
            ) : (
              <>
                {resources.length > 0 && <LiveReferenceList resources={resources} />}
                {links.length > 0 && <SecretReferenceList references={links} />}
              </>
            )}
          </TabsContent>
          <TabsContent value="leaks">
            <SecretLeaksTab secretId={id} />
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
