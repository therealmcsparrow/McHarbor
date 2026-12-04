// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Alert } from '@resources/components/ui/Alert';
import { formatDateOnly } from '@resources/utils/format';
import { useCatalogTrust } from '../hooks/useCatalogTrust';
import type { CatalogTrustReason, CatalogTrustSource } from '../types/plugins';

// Each has a `trust.title.<reason>` key in the plugins bundle; a reason a newer backend adds is skipped, not shown as a raw key.
const REASONS: CatalogTrustReason[] = [
  'expired',
  'replayed',
  'untrusted_key',
  'trust_unreadable',
  'metadata_missing',
  'index_mismatch',
];

function isRefusal(s: CatalogTrustSource): s is CatalogTrustSource & { reason: CatalogTrustReason } {
  return (s.state === 'refused' || s.state === 'stored_copy') && !!s.reason && REASONS.includes(s.reason);
}

/** One banner per catalog source this host refused, with the server's own message under a fixed title. */
export function CatalogTrustBanner() {
  const { t } = useTranslation('plugins');
  const trust = useCatalogTrust();
  // A failed trust read stays quiet on purpose: the catalog query beside it already reports an unreachable
  // host, and a second error here would hide nothing the Store needs.
  const refused = (trust.data?.sources ?? []).filter(isRefusal);
  if (refused.length === 0) return null;
  return (
    <div className="flex shrink-0 flex-col gap-2" data-testid="catalog-trust-banner">
      {refused.map((source) => (
        <Alert key={source.name} variant="warning" title={`${source.name}: ${t(`trust.title.${source.reason}`)}`}>
          <p className="text-sm">{source.message}</p>
          {source.using_stored_copy && source.accepted_at && (
            <p className="mt-1 text-xs text-muted-foreground">
              {t('trust.usingCopy', { date: formatDateOnly(source.accepted_at) })}
            </p>
          )}
        </Alert>
      ))}
    </div>
  );
}
