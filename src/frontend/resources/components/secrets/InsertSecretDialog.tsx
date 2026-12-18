// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconArrowLeft, IconKey, IconPlus, IconSearch } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Spinner } from '@resources/components/ui/Spinner';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { useFirstMissingPermission } from '@resources/hooks/useFirstMissingPermission';
import { useSecretsList } from '@resources/hooks/useSecretsList';
import { PERM } from '@core/auth/permissionKeys';
import { buildSecretTree } from './insert-secret-tree';
import { InsertSecretTree } from './InsertSecretTree';
import { InsertExternalPane } from './InsertExternalPane';
import { Tabs, TabsList, TabsTrigger } from '@resources/components/ui/Tabs';
import { NewSecretPane, narrowestScope } from './NewSecretPane';
import type { LinkScope } from './secret-field-registry';
import { secretReference, type Secret } from '@core/types/secrets';

const TEXT_INSERT_SCOPES: readonly LinkScope[] = ['global', 'environment'];

type InsertSecretDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Called with the `${secret:NAME}` reference and the chosen secret, so a linked field can use its id. */
  onSelect: (reference: string, secret: Secret) => void;
  /** Restricts both the list and the new-secret scopes; a text insert leaves it unset. */
  allowedScopes?: readonly LinkScope[];
  /** True when the choice becomes a link on a `<SecretField>`, which also needs secrets.use. */
  linking?: boolean;
  /** Text inserts only: adds the External tab, called with a `${secret:ext://...}` reference. */
  onSelectExternal?: (reference: string) => void;
};

/**
 * The picker that opens on a right-click in a text field.
 *
 * It lists names and scopes and nothing else. There is no value here and no
 * way to ask for one — the list endpoint does not return values, and reading
 * one costs an approved elevation, a step-up confirmation and an audit entry
 * (see the Secrets page). What this dialog inserts is a *reference*; the
 * substitution happens server-side at deploy time.
 *
 * Application credentials (`system = 1`) are excluded. They belong to a host
 * module, are not referenced by name, and would be noise in a list whose whole
 * job is "which of my secrets did I mean?".
 */
export function InsertSecretDialog({ open: isOpen, onOpenChange, ...rest }: InsertSecretDialogProps) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        {/* The content unmounts on close, so the body's search, pane and create state start fresh each time. */}
        <InsertSecretBody onOpenChange={onOpenChange} {...rest} />
      </DialogContent>
    </Dialog>
  );
}

type InsertSecretBodyProps = Omit<InsertSecretDialogProps, 'open'>;

function InsertSecretBody({
  onOpenChange,
  onSelect,
  allowedScopes,
  linking = false,
  onSelectExternal,
}: InsertSecretBodyProps) {
  const { t } = useTranslation('secrets');
  const { data: secrets = [], isLoading } = useSecretsList();
  const [query, setQuery] = useState('');
  const [collapsed, setCollapsed] = useState<string[]>([]);
  const [creating, setCreating] = useState(false);
  const [pane, setPane] = useState<'vault' | 'external'>('vault');
  const missing = useFirstMissingPermission([PERM.SECRETS_MANAGE, ...(linking ? [PERM.SECRETS_USE] : [])]);
  const newScopes = allowedScopes ?? TEXT_INSERT_SCOPES;

  const matches = useMemo(() => {
    const needle = query.trim().toLowerCase();
    const inScope = secrets.filter((secret) => !allowedScopes || allowedScopes.includes(secret.scope as LinkScope));
    if (needle === '') return inScope;
    return inScope.filter(
      (secret) =>
        secret.name.toLowerCase().includes(needle) ||
        (secret.description ?? '').toLowerCase().includes(needle) ||
        (secret.stackName ?? '').toLowerCase().includes(needle),
    );
  }, [secrets, query, allowedScopes]);

  const tree = useMemo(() => buildSecretTree(matches), [matches]);

  const toggle = (key: string) =>
    setCollapsed((current) => (current.includes(key) ? current.filter((entry) => entry !== key) : [...current, key]));

  const choose = (secret: Secret) => {
    onSelect(secretReference(secret.name), secret);
    onOpenChange(false);
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('insert.title')}</DialogTitle>
        <DialogDescription>{t('insert.description')}</DialogDescription>
      </DialogHeader>

      {onSelectExternal && !linking && !creating && (
        <Tabs value={pane} onValueChange={(v) => setPane(v === 'external' ? 'external' : 'vault')}>
          <TabsList>
            <TabsTrigger value="vault">{t('sources.insert.tabVault')}</TabsTrigger>
            <TabsTrigger value="external">{t('sources.insert.tabExternal')}</TabsTrigger>
          </TabsList>
        </Tabs>
      )}

      {pane === 'external' && onSelectExternal && !linking ? (
        <InsertExternalPane
          onInsert={(reference) => {
            onSelectExternal(reference);
            onOpenChange(false);
          }}
        />
      ) : creating ? (
        <div className="space-y-3">
          <Button type="button" variant="ghost" size="sm" onClick={() => setCreating(false)}>
            <IconArrowLeft className="size-4" />
            {t('insert.back')}
          </Button>
          <NewSecretPane
            defaultScope={narrowestScope(newScopes)}
            allowedScopes={newScopes}
            needsUse={linking}
            onCancel={() => setCreating(false)}
            onCreated={choose}
          />
        </div>
      ) : (
        <div className="space-y-3">
          <div className="flex items-center gap-2">
            <div className="relative min-w-0 flex-1">
              <IconSearch className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                variant="outline"
                value={query}
                onChange={(evt) => setQuery(evt.target.value)}
                placeholder={t('insert.searchPlaceholder')}
                className="pl-8"
                aria-label={t('insert.searchPlaceholder')}
              />
            </div>
            <Button
              type="button"
              variant="outline"
              permission={missing ?? PERM.SECRETS_MANAGE}
              onClick={() => setCreating(true)}
            >
              <IconPlus className="size-4" />
              {t('field.newSecret')}
            </Button>
          </div>

          {isLoading ? (
            <div className="flex justify-center py-8">
              <Spinner />
            </div>
          ) : matches.length === 0 ? (
            <EmptyState
              icon={<IconKey className="size-5" />}
              title={secrets.length === 0 ? t('insert.emptyTitle') : t('insert.noMatchTitle')}
              description={secrets.length === 0 ? t('insert.emptyDescription') : t('insert.noMatchDescription')}
            />
          ) : (
            <InsertSecretTree
              nodes={tree}
              collapsed={collapsed}
              onToggle={toggle}
              onSelect={choose}
              forceExpanded={query.trim() !== ''}
              selectPermission={linking ? PERM.SECRETS_USE : undefined}
            />
          )}

          <p className="text-xs text-muted-foreground">{t('insert.hint')}</p>
        </div>
      )}
    </>
  );
}
