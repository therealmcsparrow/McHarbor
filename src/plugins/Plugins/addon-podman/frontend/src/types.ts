// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** Must stay in step with backend/model.go. */
export type PodmanStatus = { podman: boolean; apiVersion?: string; reason?: string };

export type PodContainer = { id: string; name: string; state: string };

export type Pod = {
  id: string;
  name: string;
  status: string;
  created: string;
  infraId?: string;
  networks: string[];
  labels?: Record<string, string>;
  containerCount: number;
  runningCount: number;
  containers: PodContainer[];
  environmentId: string;
};

export type PodAction = 'start' | 'stop' | 'restart' | 'pause' | 'unpause' | 'kill';

export type KubeInput = { yaml: string; replace?: boolean; force?: boolean };

export type KubeReport = { pods: string[]; volumes: string[]; errors?: string[] };

/** Must stay in step with QuadletList and QuadletUnit in backend/quadlet.go. */
export type QuadletUnit = {
  name: string;
  kind: 'container' | 'pod' | 'kube';
  service: string;
  size: number;
  modTime?: string;
  activeState?: string;
};

export type QuadletList = { available: boolean; reason?: string; rootless: boolean; units: QuadletUnit[] };

export type QuadletAction = 'start' | 'stop';
