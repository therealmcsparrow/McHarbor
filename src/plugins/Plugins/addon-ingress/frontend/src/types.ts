// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Mirrors Route in backend/model.go. */
export type CertInfo = {
  host: string;
  notAfter: string;
  notBefore: string;
  issuer: string;
  daysLeft: number;
};

export type IngressRoute = {
  id: string;
  environmentId: string;
  host: string;
  pathPrefix: string;
  stripPrefix: boolean;
  target: string;
  port: number;
  redirectHttps: boolean;
  authUser: string;
  hasAuth: boolean;
  allowIps: string[];
  lastError: string;
  cert?: CertInfo;
};

/** Mirrors RouteInput in backend/model.go. */
export type RouteInput = {
  host: string;
  pathPrefix: string;
  stripPrefix: boolean;
  target: string;
  port: number;
  redirectHttps: boolean;
  authUser: string;
  password: string;
  clearAuth: boolean;
  allowIps: string[];
};

/** Mirrors ControllerStatus in backend/model.go. */
export type ControllerStatus = {
  installed: boolean;
  running: boolean;
  state: string;
  image: string;
  acmeEmail: string;
  lastError: string;
  container: string;
  network: string;
  startedAt: string;
  routeCount: number;
  /** The installed controller runs an image other than the one new installs use. */
  upgradeAvailable: boolean;
};
