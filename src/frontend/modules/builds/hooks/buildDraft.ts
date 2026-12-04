// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { BuildDefinition, BuildDefinitionInput, BuilderMultiPlatform } from './useBuilds';

/** The editor's form state: lists are edited as text, one entry per line. */
export type BuildDraft = Omit<BuildDefinitionInput, 'buildArgs' | 'platforms' | 'tagTemplates'> & {
  buildArgsText: string;
  platforms: string[];
  tagsText: string;
};

export function emptyDraft(builderEnvironmentId: string): BuildDraft {
  return {
    name: '',
    repoUrl: '',
    ref: 'main',
    gitUsername: '',
    gitTokenRef: '',
    contextPath: '.',
    dockerfilePath: 'Dockerfile',
    target: '',
    buildArgsText: '',
    platforms: [],
    tagsText: 'latest\n{{short_commit}}',
    repository: '',
    push: true,
    noCache: false,
    builderEnvironmentId,
    schedule: '0 3 * * *',
    scheduleEnabled: false,
    redeployStacks: false,
  };
}

export function draftFrom(d: BuildDefinition): BuildDraft {
  return {
    name: d.name,
    repoUrl: d.repoUrl,
    ref: d.ref,
    gitUsername: d.gitUsername,
    gitTokenRef: d.gitTokenRef,
    contextPath: d.contextPath,
    dockerfilePath: d.dockerfilePath,
    target: d.target,
    buildArgsText: Object.entries(d.buildArgs)
      .map(([key, value]) => `${key}=${value}`)
      .join('\n'),
    platforms: [...d.platforms],
    tagsText: d.tagTemplates.join('\n'),
    repository: d.repository,
    push: d.push,
    noCache: d.noCache,
    builderEnvironmentId: d.builderEnvironmentId,
    schedule: d.schedule || '0 3 * * *',
    scheduleEnabled: d.scheduleEnabled,
    redeployStacks: d.redeployStacks,
  };
}

const lines = (text: string) =>
  text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);

/**
 * Turns the draft into the request body. A line without `=` becomes an argument
 * with an empty value; the server validates names, so nothing is dropped here.
 */
export function inputFrom(draft: BuildDraft): BuildDefinitionInput {
  const buildArgs: Record<string, string> = {};
  for (const line of lines(draft.buildArgsText)) {
    const at = line.indexOf('=');
    if (at < 0) buildArgs[line] = '';
    else buildArgs[line.slice(0, at).trim()] = line.slice(at + 1);
  }
  return {
    name: draft.name,
    repoUrl: draft.repoUrl,
    ref: draft.ref,
    gitUsername: draft.gitUsername,
    gitTokenRef: draft.gitTokenRef,
    contextPath: draft.contextPath,
    dockerfilePath: draft.dockerfilePath,
    target: draft.target,
    buildArgs,
    platforms: cleanPlatforms(draft.platforms),
    tagTemplates: lines(draft.tagsText),
    repository: draft.repository,
    push: draft.push,
    noCache: draft.noCache,
    builderEnvironmentId: draft.builderEnvironmentId,
    schedule: draft.scheduleEnabled ? draft.schedule : '',
    scheduleEnabled: draft.scheduleEnabled,
    redeployStacks: draft.redeployStacks,
  };
}

const cleanPlatforms = (platforms: string[]) => platforms.map((p) => p.trim()).filter(Boolean);

export type DraftProblem =
  | 'builds.multiPlatform.needsPush'
  | 'builds.multiPlatform.unsupported'
  | 'builds.multiPlatform.connection';

/**
 * Mirrors validate.go and validateForSave: several platforms build a manifest list, which
 * only a registry can hold, on a builder that runs docker buildx. Returns the key to show.
 */
export function draftProblem(draft: BuildDraft, builderMultiPlatform?: BuilderMultiPlatform): DraftProblem | null {
  if (cleanPlatforms(draft.platforms).length < 2) return null;
  if (!draft.push) return 'builds.multiPlatform.needsPush';
  if (builderMultiPlatform === 'unsupported') return 'builds.multiPlatform.unsupported';
  if (builderMultiPlatform === 'connection') return 'builds.multiPlatform.connection';
  return null;
}
