// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useQuery } from '@tanstack/react-query';
import { api } from '@core/api/client';
import type { HostMetrics } from '@core/types/docker';
import type { SecretLink } from '@resources/components/secrets/SecretField';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentUploadActive } from '@resources/stores/upload-activity';

type EnvironmentInfo = {
  runtime?: string;
  runtimeRootless?: boolean;
  runtimeVersion?: string;
  capabilities?: { swarm: boolean; buildCachePrune: boolean };
  location?: { latitude: number; longitude: number; label?: string } | null;
  publicHost?: string;
  id: string;
  name: string;
  connectionType: string;
  socketPath?: string;
  host?: string;
  port?: number;
  /** "[encrypted]" when an own value is stored; the value itself never reaches the browser. */
  tlsCa?: string;
  tlsCert?: string;
  tlsKey?: string;
  tlsCaLink?: SecretLink | null;
  tlsCertLink?: SecretLink | null;
  tlsKeyLink?: SecretLink | null;
  dockerVersion: string | null;
  isDefault: boolean;
  isActive: boolean;
  lastConnected: string | null;
  scheduledUpdateCheckEnabled: boolean;
  automaticImagePruningEnabled: boolean;
  trackContainerEventsEnabled: boolean;
  collectContainerMetricsEnabled: boolean;
  highlightContainerChangesEnabled: boolean;
  dockerDiskUsageNotificationsEnabled: boolean;
  dockerDiskUsageThresholdPercent: number;
  dockerDiskUsageUseGlobalDefault: boolean;
  timezone: string;
  logRetentionDays: number;
  containerPruneEnabled: boolean;
  containerPruneStoppedDays: number;
  imagePruneDanglingOnly: boolean;
  autoUpdateEnabled: boolean;
  autoUpdateWindowStart: string;
  autoUpdateWindowEnd: string;
  autoUpdateDays: string;
  metricRetentionHours: number;
  agentStatus?: string;
  agentHostname?: string;
  agentOs?: string;
  agentArch?: string;
  agentVersion?: string;
  agentBuild?: string;
  agentHostIp?: string;
  agentTlsMode?: string;
  agentInstallKind?: string;
  agentLastSeen?: string;
  pendingConnectionType?: string;
  pendingMigrationStartedAt?: string;
  migrationRevertTo?: string;
};

type DashboardStats = {
  containers: {
    total: number;
    running: number;
    stopped: number;
    paused: number;
    restarting: number;
    killed: number;
  };
  images: number;
  volumes: number;
  networks: number;
  cpuHistory?: Array<{ timestamp: string; value: number }>;
  memoryHistory?: Array<{ timestamp: string; value: number }>;
  networkRxHistory?: Array<{ timestamp: string; value: number }>;
  networkTxHistory?: Array<{ timestamp: string; value: number }>;
  blockReadHistory?: Array<{ timestamp: string; value: number }>;
  blockWriteHistory?: Array<{ timestamp: string; value: number }>;
};

type EnvironmentUpdateSummary = {
  checked: number;
  available: number;
  errors: number;
};

type EnvironmentImageUpdateResult = {
  containerId: string;
  updateAvailable: boolean;
  error?: string;
};

type ComponentVersion = {
  name: string;
  version: string;
};

export type AgentVersionInfo = {
  envId: string;
  envName: string;
  status: string;
  hostname?: string;
  os?: string;
  arch?: string;
  agentVersion?: string;
  dockerVersion?: string;
  lastSeen?: string;
};

export type VersionInfo = {
  mcharbor: ComponentVersion;
  agents: AgentVersionInfo[];
};

export type { EnvironmentInfo, DashboardStats, EnvironmentUpdateSummary };

export type EnvironmentTestStep = {
  name: string;
  status: 'pass' | 'fail' | 'warn' | 'skip';
  detail?: string;
  latency?: string;
};

export type EnvironmentTestResult = {
  envId: string;
  envName: string;
  orchestrator: 'docker';
  overall: 'pass' | 'fail' | 'warn';
  steps: EnvironmentTestStep[];
  dockerVersion?: string;
  duration: string;
  startedAt: string;
  completedAt: string;
};

export function useEnvironment(id: string) {
  return useQuery({
    queryKey: ['environments', id],
    queryFn: () => api.get<EnvironmentInfo>(`/environments/${id}`).then(assertSuccess),
    enabled: !!id,
  });
}

export function useEnvironmentMetrics(envId: string, enabled = true) {
  const uploadActive = useEnvironmentUploadActive(envId);
  return useQuery({
    queryKey: ['dashboard-stats', envId],
    queryFn: () => api.get<DashboardStats>('/dashboard/stats', { env: envId }).then(assertSuccess),
    refetchInterval: enabled && !uploadActive ? 15_000 : false,
    enabled: enabled && !!envId && !uploadActive,
  });
}

export function useEnvironmentUpdateSummary(envId: string, enabled = true) {
  const uploadActive = useEnvironmentUploadActive(envId);
  return useQuery({
    queryKey: ['environment-update-summary', envId],
    queryFn: async (): Promise<EnvironmentUpdateSummary> => {
      const results = await api
        .post<EnvironmentImageUpdateResult[]>(`/containers/check-updates?env=${encodeURIComponent(envId)}`, {})
        .then(assertSuccess);

      return {
        checked: results.length,
        available: results.filter((result) => result.updateAvailable).length,
        errors: results.filter((result) => !!result.error).length,
      };
    },
    enabled: enabled && !!envId && !uploadActive,
    // Each run calls DistributionInspect against the registry for every running
    // container, so the summary is held ten minutes and not refetched on focus.
    staleTime: 10 * 60 * 1000,
    gcTime: 30 * 60 * 1000,
    refetchOnWindowFocus: false,
    retry: 1,
  });
}

export function useEnvironmentHostMetrics(envId: string) {
  const uploadActive = useEnvironmentUploadActive(envId);
  return useQuery({
    queryKey: ['host-metrics', envId],
    queryFn: () => api.get<HostMetrics>('/metrics/host', { env: envId }).then(assertSuccess),
    refetchInterval: uploadActive ? false : 30_000,
    enabled: !!envId && !uploadActive,
  });
}

export function useVersionInfo() {
  return useQuery({
    queryKey: ['versions'],
    queryFn: () => api.get<VersionInfo>('/versions').then(assertSuccess),
    refetchInterval: 30_000,
  });
}
