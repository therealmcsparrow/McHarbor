// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { lazy } from 'react';
import type { SlotContribution } from '@core/module/types';
import { BUILTIN_WIDGET_DEFINITIONS, type WidgetProps } from '@resources/widgets/catalog';
import type { ComponentType } from 'react';

type WidgetDecl = { ids: readonly string[]; component: ComponentType<WidgetProps> };

const ResourceSummaryWidget = lazy(() => import('@widgets/resource-summary/ResourceSummaryWidget'));
const HostInfoWidget = lazy(() => import('@widgets/host-info/HostInfoWidget'));
const MetricChartWidget = lazy(() => import('@widgets/metric-chart/MetricChartWidget'));
const ActivityFeedWidget = lazy(() => import('@widgets/activity-feed/ActivityFeedWidget'));
const LifecycleFeedWidget = lazy(() => import('@widgets/lifecycle-feed/LifecycleFeedWidget'));
const ContainerListWidget = lazy(() => import('@widgets/container-list/ContainerListWidget'));
const StackStatusWidget = lazy(() => import('@widgets/stack-status/StackStatusWidget'));
const ResourceDonutWidget = lazy(() => import('@widgets/resource-donut/ResourceDonutWidget'));
const TopConsumersWidget = lazy(() => import('@widgets/top-consumers/TopConsumersWidget'));
const ContainerStatesWidget = lazy(() => import('@widgets/container-states/ContainerStatesWidget'));
const WorkloadHeatmapWidget = lazy(() => import('@widgets/workload-heatmap/WorkloadHeatmapWidget'));
const RestartTrackerWidget = lazy(() => import('@widgets/restart-tracker/RestartTrackerWidget'));
const PortMapWidget = lazy(() => import('@widgets/port-map/PortMapWidget'));
const ContainerAgeWidget = lazy(() => import('@widgets/container-age/ContainerAgeWidget'));
const StorageBreakdownWidget = lazy(() => import('@widgets/storage-breakdown/StorageBreakdownWidget'));
const CapacityHeadroomWidget = lazy(() => import('@widgets/capacity-headroom/CapacityHeadroomWidget'));
const StatusHistoryWidget = lazy(() => import('@widgets/status-history/StatusHistoryWidget'));
const WorkflowRunsWidget = lazy(() => import('@widgets/workflow-runs/WorkflowRunsWidget'));
const QuickActionsWidget = lazy(() => import('@widgets/quick-actions/QuickActionsWidget'));
const AlertSummaryWidget = lazy(() => import('@widgets/alert-summary/AlertSummaryWidget'));
const VulnerabilitySummaryWidget = lazy(() => import('@widgets/vulnerability-summary/VulnerabilitySummaryWidget'));
const FleetHealthWidget = lazy(() => import('@widgets/fleet-health/FleetHealthWidget'));
const NeedsAttentionWidget = lazy(() => import('@widgets/needs-attention/NeedsAttentionWidget'));
const DriftStatusWidget = lazy(() => import('@widgets/drift-status/DriftStatusWidget'));
const InstanceBackupStatusWidget = lazy(() => import('@widgets/instance-backup-status/InstanceBackupStatusWidget'));
const UpdateQueueWidget = lazy(() => import('@widgets/update-queue/UpdateQueueWidget'));
const SnapshotStatusWidget = lazy(() => import('@widgets/snapshot-status/SnapshotStatusWidget'));
const MyAppsWidget = lazy(() => import('@widgets/my-apps/MyAppsWidget'));
const SiteMapWidget = lazy(() => import('@widgets/site-map/SiteMapWidget'));

const DASHBOARD_WIDGETS: WidgetDecl[] = [
  { ids: ['containers', 'images', 'volumes', 'networks'], component: ResourceSummaryWidget },
  { ids: ['cpu-cores', 'total-memory', 'docker-version', 'disk-usage', 'uptime'], component: HostInfoWidget },
  { ids: ['cpu-chart', 'memory-chart', 'network-io-chart', 'disk-io-chart'], component: MetricChartWidget },
  { ids: ['activity-feed'], component: ActivityFeedWidget },
  { ids: ['lifecycle-feed'], component: LifecycleFeedWidget },
  { ids: ['container-list'], component: ContainerListWidget },
  { ids: ['stack-status'], component: StackStatusWidget },
  { ids: ['resource-donut'], component: ResourceDonutWidget },
  { ids: ['top-cpu-consumers', 'top-memory-consumers'], component: TopConsumersWidget },
  { ids: ['container-states'], component: ContainerStatesWidget },
  { ids: ['workload-heatmap'], component: WorkloadHeatmapWidget },
  { ids: ['restart-tracker'], component: RestartTrackerWidget },
  { ids: ['port-map'], component: PortMapWidget },
  { ids: ['container-age'], component: ContainerAgeWidget },
  { ids: ['storage-breakdown'], component: StorageBreakdownWidget },
  { ids: ['capacity-headroom'], component: CapacityHeadroomWidget },
  { ids: ['status-history'], component: StatusHistoryWidget },
  { ids: ['workflow-runs'], component: WorkflowRunsWidget },
  { ids: ['quick-actions'], component: QuickActionsWidget },
  { ids: ['alert-summary'], component: AlertSummaryWidget },
  { ids: ['vulnerability-summary'], component: VulnerabilitySummaryWidget },
  { ids: ['fleet-health'], component: FleetHealthWidget },
  { ids: ['needs-attention'], component: NeedsAttentionWidget },
  { ids: ['drift-status'], component: DriftStatusWidget },
  { ids: ['instance-backup-status'], component: InstanceBackupStatusWidget },
  { ids: ['update-queue'], component: UpdateQueueWidget },
  { ids: ['snapshot-status'], component: SnapshotStatusWidget },
  { ids: ['my-apps'], component: MyAppsWidget },
  { ids: ['site-map'], component: SiteMapWidget },
];

const COMPONENTS = new Map(DASHBOARD_WIDGETS.flatMap((decl) => decl.ids.map((id) => [id, decl.component] as const)));

/**
 * The built-in widgets as `dashboard.widget` contributions, in catalogue order. A catalogue entry
 * with no component here is a defect, so it is left out rather than shipped as a blank tile.
 */
export const DASHBOARD_WIDGET_CONTRIBUTIONS: SlotContribution<'dashboard.widget'>[] =
  BUILTIN_WIDGET_DEFINITIONS.flatMap(({ id, ...meta }, order) => {
    const component = COMPONENTS.get(id);
    return component ? [{ id, order, meta, component }] : [];
  });
