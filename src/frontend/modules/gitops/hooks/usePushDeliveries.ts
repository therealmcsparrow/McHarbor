// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';

export type PushResultStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'skipped' | 'superseded';

/** Must stay in sync with `PushResult` in modules/gitops/push.go. */
export type PushResult = {
  id: string;
  stackName: string;
  environmentId: string;
  status: PushResultStatus;
  actor: string;
  message: string;
  startedAt?: string;
  finishedAt?: string;
};

/** Must stay in sync with `PushDelivery` in modules/gitops/push.go. */
export type PushDelivery = {
  id: string;
  repoId: string;
  forgeDeliveryId: string;
  forge: string;
  ref: string;
  branch: string;
  before: string;
  after: string;
  mode: '' | 'payload' | 'diff' | 'all';
  changedCount: number;
  status: 'accepted' | 'no_match' | 'ignored' | 'failed';
  note: string;
  receivedAt: string;
  results: PushResult[];
};

/** The path a forge posts to; the repository id selects the secret that signs it. */
export function pushWebhookUrl(baseUrl: string, repoId: string): string {
  return `${baseUrl}/api/webhooks/gitops/push?repo=${encodeURIComponent(repoId)}`;
}

/** The last 50 deliveries of one repository, polled while the panel is open so a queued redeploy settles. */
export function usePushDeliveries(repoId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['gitops-push-deliveries', repoId],
    queryFn: () =>
      api.get<PushDelivery[]>(`/gitops/repos/${encodeURIComponent(repoId)}/push-deliveries`).then(assertSuccess),
    enabled,
    refetchInterval: enabled ? 10_000 : false,
  });
}
