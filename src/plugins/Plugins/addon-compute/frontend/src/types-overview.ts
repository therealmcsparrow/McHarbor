// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { Capability, Network, Pool, UnavailableReason } from './types';

export interface OverviewEntry {
  environmentId: string;
  name: string;
  computeEnabled: boolean;
  available: boolean;
  unavailableReason?: UnavailableReason;
  capability?: Capability;
  pools?: Pool[];
  networks?: Network[];
  cachedImages: number;
  setupComplete: boolean;
  sharedLibrary?: boolean;
}

export interface Overview {
  environments: OverviewEntry[];
}

export interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  error?: string;
  code?: string;
}

export interface Locations {
  id?: string;
  scopeId: string;
  name?: string;
  vmPath?: string;
  diskPath?: string;
  imagePath?: string;
  createdAt?: string;
  updatedAt?: string;
}

export type LocationSource = 'dataRoot' | 'global' | 'environment' | 'agent';

export interface EffectiveLocations {
  environmentId: string;
  name?: string;
  vmPath?: string;
  diskPath?: string;
  imagePath?: string;
  vmSource: LocationSource;
  diskSource: LocationSource;
  imageSource: LocationSource;
  applied: boolean;
  lastError?: string;
}

export interface EnvironmentRef {
  id: string;
  name?: string;
}

export interface LocationsView {
  global: Locations;
  overrides: Locations[];
  available: EnvironmentRef[];
  agentDefaults: Locations;
}

export type DataRootFollowState = 'applied' | 'not_applied' | 'pending_move' | 'rolled_back' | 'move_required';
export type DataRootNotAppliedReason = 'guests_running' | 'agent_refused' | 'no_agent' | 'root_cleared';

/** Mirrors DataRootFollow in backend/data_root.go. */
export interface DataRootFollow {
  path: string;
  previousRoot?: string;
  moveId?: string;
  state: DataRootFollowState;
  reason?: DataRootNotAppliedReason;
  lastError?: string;
  updatedAt?: string;
}

export type DataRootMovePhase =
  | 'idle'
  | 'copying'
  | 'switched'
  | 'grace'
  | 'purging'
  | 'purged'
  | 'kept'
  | 'rolled_back'
  | 'refused'
  | 'done';

export interface DataRootMoveRoots {
  vmRoot?: string;
  ctRoot?: string;
  imageRoot?: string;
}

/** Mirrors DataRootMoveStatus in backend/data_root_participant.go; state is the host's delegate vocabulary. */
export interface DataRootMoveStatus {
  state: 'pending' | 'running' | 'done' | 'failed';
  message?: string;
  progress: number;
  phase: DataRootMovePhase;
  environmentId: string;
  moveId?: string;
  dataRoot?: string;
  reason?: string;
  error?: string;
  bytesMoved: number;
  bytesTotal: number;
  from: DataRootMoveRoots;
  to: DataRootMoveRoots;
  stoppedGuests: string[];
  guestsToStart: string[];
  graceHours: number;
  switchedAt?: string;
  healthySince?: string;
  healthUntil?: string;
  deleteAfter?: string;
  sourceKept: boolean;
}

export interface EnvironmentLocationsView {
  stored: Locations;
  effective: EffectiveLocations;
  global: Locations;
  agentDefaults: Locations;
  dataRoot?: DataRootFollow;
}
