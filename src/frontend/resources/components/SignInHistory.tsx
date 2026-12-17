// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconLogin2 } from '@tabler/icons-react';
import { Badge } from '@resources/components/ui/Badge';
import { EmptyState } from '@resources/components/ui/EmptyState';
import { ErrorState } from '@resources/components/ui/ErrorState';
import { Flex } from '@resources/components/ui/Layout';
import { Spinner } from '@resources/components/ui/Spinner';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@resources/components/ui/Table';
import { TablePagination } from '@resources/components/TablePagination';
import { SIGN_IN_PAGE_SIZE, useSignIns, type SignInView } from '@resources/hooks/useSignIns';
import { formatDate } from '@resources/utils/format';

type SignInHistoryProps = {
  /** `null` shows the caller's own history; a user id shows that user's to an administrator. */
  userId: string | null;
};

/** Failure reasons the backend reports, mapped to literal keys so every one is checkable. */
const REASON_KEYS: Record<string, string> = {
  invalid_credentials: 'signIns.reason.invalid_credentials',
  disabled: 'signIns.reason.disabled',
  locked: 'signIns.reason.locked',
  ip_locked: 'signIns.reason.ip_locked',
  service_principal: 'signIns.reason.service_principal',
  not_provisioned: 'signIns.reason.not_provisioned',
  directory_unavailable: 'signIns.reason.directory_unavailable',
  other: 'signIns.reason.other',
};

export function SignInHistory({ userId }: SignInHistoryProps) {
  const { t } = useTranslation('security');
  const [page, setPage] = useState(1);
  const { data, isLoading, isError, error, refetch, isFetching } = useSignIns(userId, page);

  if (isLoading) {
    return (
      <Flex align="center" justify="center" className="h-32">
        <Spinner size="lg" />
      </Flex>
    );
  }
  if (isError) {
    return (
      <ErrorState
        variant="inline"
        title={t('signIns.loadFailed')}
        error={error}
        onRetry={() => void refetch()}
        retrying={isFetching}
      />
    );
  }
  const items = data?.items ?? [];
  if (items.length === 0) {
    return <EmptyState variant="compact" icon={<IconLogin2 className="size-5" />} title={t('signIns.empty')} />;
  }
  const total = data?.total ?? items.length;
  const from = (page - 1) * SIGN_IN_PAGE_SIZE + 1;

  return (
    <div className="space-y-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('signIns.time')}</TableHead>
            <TableHead>{t('signIns.ip')}</TableHead>
            <TableHead>{t('signIns.browser')}</TableHead>
            <TableHead>{t('signIns.result')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((row) => (
            <SignInRow key={row.id} row={row} />
          ))}
        </TableBody>
      </Table>
      {(data?.total_pages ?? 1) > 1 && (
        <TablePagination
          page={page}
          totalPages={data?.total_pages ?? 1}
          pageSize={SIGN_IN_PAGE_SIZE}
          from={from}
          to={from + items.length - 1}
          total={total}
          onPageChange={setPage}
        />
      )}
    </div>
  );
}

function SignInRow({ row }: { row: SignInView }) {
  const { t } = useTranslation('security');
  const reasonKey = row.reason ? (REASON_KEYS[row.reason] ?? REASON_KEYS.other) : '';
  return (
    <TableRow>
      <TableCell className="text-xs whitespace-nowrap">{formatDate(row.createdAt)}</TableCell>
      <TableCell className="font-mono text-xs">{row.ipAddress || t('sessions.unknownIp')}</TableCell>
      <TableCell className="text-xs">
        <span title={row.userAgent || undefined}>{row.browser || t('sessions.unknownAgent')}</span>
      </TableCell>
      <TableCell className="text-xs">
        <Flex align="center" gap={2} wrap>
          {row.succeeded ? (
            <Badge variant="success">{t('signIns.succeeded')}</Badge>
          ) : (
            <Badge variant="destructive">{t('signIns.failed')}</Badge>
          )}
          {reasonKey && <span className="text-muted-foreground">{t(reasonKey)}</span>}
        </Flex>
      </TableCell>
    </TableRow>
  );
}
