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
  wafMode?: WafMode;
  cert?: CertInfo;
};

/** Mirrors WAFMode in backend/waf.go. */
export type WafMode = 'off' | 'detect' | 'block';

/** Mirrors WAFSettings in backend/waf.go. */
export type WafSettings = {
  environmentId: string;
  paranoiaLevel: number;
  inboundThreshold: number;
  requestBodyLimitMiB: number;
  imageSwitchedAt: string;
  updatedBy: string;
  updatedAt: string;
};

/** Mirrors WAFExclusion in backend/waf.go. */
export type WafExclusion = {
  id: string;
  routeId: string;
  kind: 'rule' | 'target';
  ruleId: number;
  targetKind: '' | WafTargetKind;
  targetName: string;
  note: string;
  createdBy: string;
  createdAt: string;
};

export type WafTargetKind = 'args' | 'header' | 'cookie';

/** Mirrors WAFRouteState in backend/waf_service.go. */
export type WafRouteState = {
  routeId: string;
  host: string;
  pathPrefix: string;
  mode: WafMode;
  exclusions: WafExclusion[];
  /** Tied with another route's prefix (saved before ties were refused); the strictest of their modes applies. */
  prefixConflict?: boolean;
};

/** Mirrors WAFOverview in backend/waf_service.go. */
export type WafOverview = {
  settings: WafSettings;
  routes: WafRouteState[];
  installed: boolean;
  active: boolean;
  imageAvailable: boolean;
  image: string;
};

/** Mirrors WAFEvent in backend/waf_store.go. */
export type WafEvent = {
  id: string;
  environmentId: string;
  routeId: string;
  host: string;
  path: string;
  ruleId: number;
  message: string;
  severity: string;
  action: 'detected' | 'blocked';
  clientNet: string;
  at: string;
};

/** Mirrors WAFExclusionRequest in backend/waf_handler.go. */
export type WafExclusionInput = {
  kind: 'rule' | 'target';
  ruleId: number;
  targetKind?: WafTargetKind;
  targetName?: string;
  note?: string;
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
