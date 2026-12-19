// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type StoreMode = 'deploy' | 'connect';
export type TenantMode = 'per_environment' | 'single';
export type AuthKind = 'none' | 'basic' | 'bearer';
export type ShipperKind = 'docker' | 'kubernetes';

/** The store as the API shows it: never a token or a credential, only the vault secret's name. */
export type StoreView = {
  configured: boolean;
  mode?: StoreMode;
  environmentId?: string;
  url?: string;
  hostPort?: number;
  authKind?: AuthKind;
  authSecret?: string;
  tenantMode?: TenantMode;
  lokiImage?: string;
  gatewayImage?: string;
  status?: string;
  lastError?: string;
  updatedAt?: string;
  upstreamUrl?: string;
  tlsFingerprint?: string;
  /** A single-tenant connected store: environments can forge each other's labels. */
  sharedTenant?: boolean;
};

export type Shipper = {
  environmentId: string;
  kind: ShipperKind;
  target?: string;
  containerId?: string;
  status: string;
  lastError?: string;
  updatedAt: string;
};

export type ShipperRow = {
  environmentId: string;
  environmentName: string;
  shipper?: Shipper;
  retentionDays: number;
  ingestRateMb: number;
  retentionLocked: boolean;
};

export type DeployInput = { url: string; hostPort: number };
export type ConnectInput = {
  url: string;
  hostPort: number;
  upstreamUrl: string;
  authKind: AuthKind;
  authSecret: string;
  tenantMode: TenantMode;
};
export type ShipperInput = { kind: ShipperKind; target: string; acknowledgeSharedTenant?: boolean };
export type RetentionInput = { retentionDays: number; ingestRateMb: number };
export type ShipperTarget = { id: string; name: string };
export type VaultSecret = { name: string; kind?: string };
