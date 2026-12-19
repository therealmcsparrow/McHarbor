// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Mirrors the bounds the server enforces in modules/autoscaler/policy.go. */
export const AUTOSCALE_MAX_REPLICAS = 50;
export const AUTOSCALE_MAX_CPU = 1000;
export const AUTOSCALE_MAX_MEMORY = 100;
export const AUTOSCALE_MAX_RPS = 1_000_000;
export const AUTOSCALE_MIN_COOLDOWN_SECONDS = 10;
export const AUTOSCALE_MAX_COOLDOWN_SECONDS = 86_400;

/** Why a service cannot run as replicas; empty when it can. */
export type AutoscaleRefusal = '' | 'container_name' | 'fixed_ports' | 'self';

export type AutoscalePolicy = {
  stackName: string;
  service: string;
  enabled: boolean;
  minReplicas: number;
  maxReplicas: number;
  /** Docker's CPU figure per replica, where 100 is one core; 0 leaves it out. */
  cpuTarget: number;
  /** Percent of the container's memory limit; 0 leaves it out. */
  memoryTarget: number;
  /** Requests per second per replica, read from the ingress proxy; 0 leaves it out. */
  rpsTarget: number;
  scaleUpCooldownSeconds: number;
  scaleDownCooldownSeconds: number;
};

export type AutoscaleServiceView = {
  name: string;
  refusal: AutoscaleRefusal;
  policy: AutoscalePolicy;
  /** False when the service has no stored policy, so it reads off with the defaults. */
  configured: boolean;
  lastScaledAt: string;
  lastDecision: string;
  /** Why the ingress proxy could not be told about the replicas; empty when it could. */
  ingressError: string;
  /** A code for a remark about the proxy that is not a failure, such as `controller_upgrade`; empty when there is none. */
  ingressNotice: string;
};

export type AutoscaleStackView = {
  stack: string;
  environmentId: string;
  services: AutoscaleServiceView[];
};

/** The cooldown a field holds in minutes, for a value in seconds, or null when it is out of range. */
export function cooldownSeconds(minutes: number | null): number | null {
  if (minutes === null) return null;
  const seconds = Math.round(minutes * 60);
  return Number.isFinite(seconds) &&
    seconds >= AUTOSCALE_MIN_COOLDOWN_SECONDS &&
    seconds <= AUTOSCALE_MAX_COOLDOWN_SECONDS
    ? seconds
    : null;
}

/** Whether a draft would pass the server's validation, so Save can stay off until it would. */
export function policyProblem(p: AutoscalePolicy): 'bounds' | 'targets' | null {
  if (p.minReplicas < 1 || p.maxReplicas < p.minReplicas || p.maxReplicas > AUTOSCALE_MAX_REPLICAS) return 'bounds';
  if (p.enabled && p.cpuTarget === 0 && p.memoryTarget === 0 && p.rpsTarget === 0) return 'targets';
  return null;
}
