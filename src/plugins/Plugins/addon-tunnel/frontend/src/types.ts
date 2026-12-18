// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type Provider = 'cloudflare' | 'tailscale';
export type Placement = 'environment' | 'stack';

/** Mirrors Tunnel in backend/model.go. Secrets appear only as vault names. */
export type Tunnel = {
  id: string;
  environmentId: string;
  name: string;
  provider: Provider;
  placement: Placement;
  stack: string;
  network: string;
  tokenSecret: string;
  apiTokenSecret: string;
  accountId: string;
  tunnelId: string;
  zoneId: string;
  zoneName: string;
  nodeName: string;
  tailnetDomain: string;
  container: string;
  lastError: string;
  state: string;
  exposures: number;
};

/** Mirrors TunnelInput in backend/model.go. */
export type TunnelInput = Omit<Tunnel, 'id' | 'environmentId' | 'container' | 'lastError' | 'state' | 'exposures'>;

/** Mirrors Exposure in backend/model.go. */
export type Exposure = {
  id: string;
  tunnelId: string;
  hostname: string;
  target: string;
  port: number;
  listenPort: number;
  funnel: boolean;
  managedBy: string;
  lastError: string;
  /** The container the exposure was made for. */
  container: string;
  /** True while that container is stopped or gone; the hostname answers 503 or is not served. */
  suspended: boolean;
  suspendedAt: string;
};

/** Mirrors ExposureInput in backend/model.go. */
export type ExposureInput = {
  hostname: string;
  target: string;
  port: number;
  listenPort: number;
  funnel: boolean;
  /** Set only by the second confirmation a Funnel exposure needs; the server refuses a Funnel without it. */
  confirmFunnel: boolean;
};

/** A container a tunnel may publish, as GET /tunnel/tunnels/{id}/targets returns it. */
export type Target = { name: string; container: string; ports: number[] };

/** A vault entry as the host's secrets list returns it: never a value. */
export type VaultSecret = { id: string; name: string; kind?: string };
