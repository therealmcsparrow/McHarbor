// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconFolderShare, IconPlus, IconTags } from '@tabler/icons-react';
import type { ColumnDef } from '@resources/components/table-features';
import { TablePage } from '@resources/layout/TablePage';
import { Button } from '@resources/components/ui/Button';
import { Switch } from '@resources/components/ui/Switch';
import type { SearchMode } from '@resources/utils/search-filter';
import { PERM } from '@core/auth/permissionKeys';
import { useSecrets } from '@resources/hooks/useSecrets';
import { useSecretColumns } from '../pages/useSecretColumns';
import { useSecretGroups } from '../hooks/useSecretGroups';
import { useSecretFolders } from '../hooks/useSecretFolders';
import { useVaultFilters } from '../hooks/useVaultFilters';
import { useRotateDeepLink, useRotateWanted } from '../hooks/useRotateDeepLink';
import { FOLDER_ALL, FOLDER_NONE, isRestrictedPath } from '../folderPath';
import { SecretEditDialog } from './SecretEditDialog';
import { SecretFormDialog } from './SecretFormDialog';
import { RevealSecretDialog } from './RevealSecretDialog';
import { RotateSecretDialog } from './RotateSecretDialog';
import { SecretDetailSheet } from './SecretDetailSheet';
import { DeleteSecretDialog } from './DeleteSecretDialog';
import { RotationBanner } from './RotationBanner';
import { SecretImpactDialog } from './SecretImpactDialog';
import { SecretFolderTree } from './SecretFolderTree';
import { SecretBulkDialog } from './SecretBulkDialog';
import { VaultFilterControls } from './VaultFilterControls';
import { DueBanner } from './DueBanner';
import type { Secret } from '../types';

/**
 * The vault list, mounted as the Secrets destination of the Security page: a folder tree beside
 * the table, due and tag filters, bulk move and tag, and the rotation reminder banner.
 */
export function SecretsTab() {
  const { t } = useTranslation('secrets');

  // System secrets are the credentials McHarbor manages for itself. They are
  // hidden by default so the page does not open on fifty rows nobody typed.
  const [showSystem, setShowSystem] = useState(false);
  const rotateWanted = useRotateWanted();
  const {
    data: secrets = [],
    isLoading,
    isFetching,
    refetch,
  } = useSecrets({
    includeSystem: showSystem || rotateWanted !== null,
  });
  const { data: folders = [] } = useSecretFolders();

  const [query, setQuery] = useState('');
  const [searchMode, setSearchMode] = useState<SearchMode>('contains');

  const [createOpen, setCreateOpen] = useState(false);
  const [rotateTarget, setRotateTarget] = useState<Secret | null>(null);
  const [revealTarget, setRevealTarget] = useState<Secret | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Secret | null>(null);
  const [rotatedSecret, setRotatedSecret] = useState<Secret | null>(null);
  const [impactTarget, setImpactTarget] = useState<Secret | null>(null);
  const [editTarget, setEditTarget] = useState<Secret | null>(null);
  const [detailTarget, setDetailTarget] = useState<Secret | null>(null);
  const [bulk, setBulk] = useState<{ mode: 'move' | 'tag'; rows: Secret[] } | null>(null);
  useRotateDeepLink(secrets, setRotateTarget);

  const { names: groupNames, kinds: kindNames } = useSecretGroups(secrets);
  const filters = useVaultFilters(secrets);

  const [grouped, setGrouped] = useState(false);
  const [collapsed, setCollapsed] = useState<string[]>([]);
  const grouping = grouped
    ? {
        key: (secret: Secret) => secret.group?.trim() ?? '',
        label: (key: string) => key || t('groups.ungrouped'),
        collapsed,
        onToggle: (key: string) =>
          setCollapsed((current) =>
            current.includes(key) ? current.filter((entry) => entry !== key) : [...current, key],
          ),
      }
    : undefined;

  const columns = useSecretColumns({
    onRotate: setRotateTarget,
    onReveal: setRevealTarget,
    onDelete: setDeleteTarget,
    onReviewImpact: setImpactTarget,
    onEdit: setEditTarget,
    onOpenDetail: setDetailTarget,
    isRestricted: (secret) => isRestrictedPath(folders, secret.group),
  }) as ColumnDef<Secret, unknown>[];

  const banner = rotatedSecret ? (
    <RotationBanner
      secret={rotatedSecret}
      onDismiss={() => setRotatedSecret(null)}
      onReview={() => setImpactTarget(rotatedSecret)}
    />
  ) : (
    <DueBanner counts={filters.counts} onReview={filters.setDue} />
  );

  return (
    <div className="flex min-h-0 flex-1 gap-4">
      <SecretFolderTree
        folders={folders}
        selected={filters.folder}
        onSelect={filters.setFolder}
        total={secrets.length}
        ungrouped={filters.ungrouped}
      />
      <div className="flex min-w-0 flex-1 flex-col">
        <TablePage
          id="secrets"
          header={false}
          title={t('title')}
          description={t('description', { count: secrets.length })}
          banner={banner}
          search={{
            value: query,
            onChange: setQuery,
            mode: searchMode,
            onModeChange: setSearchMode,
            placeholder: t('searchPlaceholder'),
            fields: (secret: Secret) => [
              secret.name,
              secret.description,
              secret.stackName,
              secret.group,
              secret.kind,
              secret.environmentName,
              ...(secret.tags ?? []),
            ],
          }}
          savedFilters={{
            state: { query, mode: searchMode, folder: filters.folder, due: filters.due, showSystem },
            onRestore: (s) => {
              setQuery(typeof s.query === 'string' ? s.query : '');
              if (s.mode === 'contains' || s.mode === 'exact' || s.mode === 'regex') setSearchMode(s.mode);
              if (typeof s.folder === 'string') filters.setFolder(s.folder);
              if (s.due === 'all' || s.due === 'rotation' || s.due === 'expiring' || s.due === 'expired')
                filters.setDue(s.due);
              if (typeof s.showSystem === 'boolean') setShowSystem(s.showSystem);
            },
            pristine: query === '' && filters.folder === FOLDER_ALL && filters.due === 'all' && !showSystem,
            defaults: { query: '', mode: 'contains', folder: FOLDER_ALL, due: 'all', showSystem: false },
          }}
          toolbar={{
            columns: true,
            density: true,
            refresh: { onRefresh: () => void refetch(), isFetching },
            export: { filename: 'mcharbor-secrets' },
            actions: (
              <>
                <VaultFilterControls
                  due={filters.due}
                  onDueChange={filters.setDue}
                  tag={filters.tag}
                  onTagChange={filters.setTag}
                  tags={filters.tags}
                />
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <Switch checked={grouped} onCheckedChange={setGrouped} />
                  {t('groups.toggle')}
                </label>
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <Switch checked={filters.unusedOnly} onCheckedChange={filters.setUnusedOnly} />
                  {t('vaultUx.unused.filter')}
                </label>
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <Switch checked={showSystem} onCheckedChange={setShowSystem} />
                  {t('showSystem')}
                </label>
                <Button permission={PERM.SECRETS_MANAGE} onClick={() => setCreateOpen(true)}>
                  <IconPlus className="size-4" /> {t('create.title')}
                </Button>
              </>
            ),
          }}
          selectable
          batchActions={[
            {
              label: t('bulk.move.title'),
              icon: IconFolderShare,
              permission: PERM.SECRETS_MANAGE,
              onClick: (rows) => setBulk({ mode: 'move', rows: rows as Secret[] }),
            },
            {
              label: t('bulk.tag.title'),
              icon: IconTags,
              permission: PERM.SECRETS_MANAGE,
              onClick: (rows) => setBulk({ mode: 'tag', rows: rows as Secret[] }),
            },
          ]}
          columns={columns}
          data={filters.visible}
          grouping={grouping}
          loading={isLoading}
          empty={{ title: t('empty.title'), description: t('empty.description') }}
          getRowId={(row) => row.id}
        />
      </div>

      <SecretFormDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        groupSuggestions={groupNames}
        kindSuggestions={kindNames}
        defaultGroup={filters.folder === FOLDER_NONE ? '' : filters.folder}
      />
      <RotateSecretDialog
        open={rotateTarget !== null}
        onOpenChange={(isOpen2) => !isOpen2 && setRotateTarget(null)}
        secret={rotateTarget}
        onRotatedWithStale={setRotatedSecret}
      />
      <RevealSecretDialog
        open={revealTarget !== null}
        onOpenChange={(isOpen2) => !isOpen2 && setRevealTarget(null)}
        secret={revealTarget}
      />
      <DeleteSecretDialog
        open={deleteTarget !== null}
        onOpenChange={(dialogOpen) => !dialogOpen && setDeleteTarget(null)}
        secret={deleteTarget}
      />
      <SecretEditDialog
        open={editTarget !== null}
        onOpenChange={(openState) => !openState && setEditTarget(null)}
        secret={editTarget}
        groupSuggestions={groupNames}
      />
      <SecretDetailSheet
        open={detailTarget !== null}
        onOpenChange={(openState) => !openState && setDetailTarget(null)}
        secret={detailTarget}
      />
      <SecretImpactDialog
        open={impactTarget !== null}
        onOpenChange={(isOpen) => !isOpen && setImpactTarget(null)}
        secret={impactTarget}
      />
      <SecretBulkDialog
        mode={bulk?.mode ?? null}
        onClose={() => setBulk(null)}
        selected={bulk?.rows ?? []}
        folders={folders}
      />
    </div>
  );
}
