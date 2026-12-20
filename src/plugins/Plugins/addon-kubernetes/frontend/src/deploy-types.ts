// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** A cluster's data root: the folder template volumes live under, and the node it was checked on. */
export type DataRoot = {
  set: boolean;
  clusterId?: string;
  root?: string;
  node?: string;
  hostname?: string;
  validatedAt?: string;
  validatedBy?: string;
};

export type DataRootRequest = {
  /** Empty clears the root. */
  root: string;
  node: string;
  namespace?: string;
  image?: string;
};

export type TemplateEnvVar = { name: string; value: string };

export type TemplateSpec = {
  name: string;
  namespace: string;
  image: string;
  port?: number;
  env?: TemplateEnvVar[];
  storageSize: string;
  mountPath: string;
};

export type TemplateStorage = 'default' | 'dataRoot';

export type TemplateResult = {
  manifest?: string;
  objects: string[];
  storage: TemplateStorage;
  dataPath?: string;
  node?: string;
};
