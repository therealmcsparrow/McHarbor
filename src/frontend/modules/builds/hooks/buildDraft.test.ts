// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { draftFrom, draftProblem, emptyDraft, inputFrom } from './buildDraft';
import type { BuildDefinition } from './useBuilds';

describe('build draft', () => {
  it('parses build args and tags line by line, keeping secret references verbatim', () => {
    const input = inputFrom({
      ...emptyDraft('env-1'),
      name: 'web',
      buildArgsText: 'VERSION=1.2\nNPM_TOKEN=${secret:NPM_TOKEN}\n\nEQ=a=b\nEMPTY',
      tagsText: ' latest \n\n{{short_commit}}\n',
      platforms: [' linux/arm64 ', ''],
    });
    expect(input.buildArgs).toEqual({ VERSION: '1.2', NPM_TOKEN: '${secret:NPM_TOKEN}', EQ: 'a=b', EMPTY: '' });
    expect(input.tagTemplates).toEqual(['latest', '{{short_commit}}']);
    expect(input.platforms).toEqual(['linux/arm64']);
    expect(input.builderEnvironmentId).toBe('env-1');
  });

  it('sends no schedule when scheduling is off, so a disabled cron is never stored', () => {
    const input = inputFrom({ ...emptyDraft('env-1'), schedule: '0 3 * * *', scheduleEnabled: false });
    expect(input.schedule).toBe('');
    expect(inputFrom({ ...emptyDraft('env-1'), scheduleEnabled: true }).schedule).toBe('0 3 * * *');
  });

  it('refuses two or more platforms without push, since only a registry can hold a manifest list', () => {
    const multi = { ...emptyDraft('env-1'), platforms: ['linux/amd64', 'linux/arm64'] };
    expect(draftProblem({ ...multi, push: false })).toBe('builds.multiPlatform.needsPush');
    expect(draftProblem({ ...multi, push: true })).toBeNull();
    expect(draftProblem({ ...emptyDraft('env-1'), platforms: ['linux/arm64'], push: false })).toBeNull();
  });

  it('refuses several platforms on a builder that cannot run buildx, naming why', () => {
    const multi = { ...emptyDraft('env-1'), platforms: ['linux/amd64', 'linux/arm64'], push: true };
    expect(draftProblem(multi, 'unsupported')).toBe('builds.multiPlatform.unsupported');
    expect(draftProblem(multi, 'connection')).toBe('builds.multiPlatform.connection');
    expect(draftProblem(multi, 'ready')).toBeNull();
    expect(draftProblem({ ...multi, platforms: ['linux/amd64'] }, 'connection')).toBeNull();
  });

  it('builds with a Dockerfile unless a buildpack is picked, and a buildpack sends no Dockerfile path or stage', () => {
    const base = { ...emptyDraft('env-1'), dockerfilePath: 'deploy/Dockerfile', target: 'runtime' };
    expect(emptyDraft('env-1').builder).toBe('dockerfile');
    const plain = inputFrom(base);
    expect(plain.builder).toBe('dockerfile');
    expect([plain.dockerfilePath, plain.target]).toEqual(['deploy/Dockerfile', 'runtime']);
    for (const builder of ['railpack', 'nixpacks'] as const) {
      const input = inputFrom({ ...base, builder });
      expect(input.builder).toBe(builder);
      expect([input.dockerfilePath, input.target]).toEqual(['Dockerfile', '']);
    }
  });

  it('refuses several platforms on Railpack only', () => {
    const multi = { ...emptyDraft('env-1'), platforms: ['linux/amd64', 'linux/arm64'], push: true };
    expect(draftProblem({ ...multi, builder: 'railpack' })).toBe('builds.multiPlatform.railpackSingle');
    expect(draftProblem({ ...multi, builder: 'nixpacks' })).toBeNull();
    expect(draftProblem({ ...multi, builder: 'dockerfile' })).toBeNull();
    expect(draftProblem({ ...multi, builder: 'railpack', platforms: ['linux/arm64'], planNetwork: true })).toBeNull();
  });

  it('asks Railpack for push and the planning-network switch, and sends the switch only for buildpacks', () => {
    const rp = { ...emptyDraft('env-1'), builder: 'railpack' as const, push: true, planNetwork: true };
    expect(draftProblem({ ...rp, push: false })).toBe('builds.builder.railpackNeedsPush');
    expect(draftProblem({ ...rp, planNetwork: false })).toBe('builds.builder.planNetworkRequired');
    expect(draftProblem(rp, 'unsupported')).toBe('builds.multiPlatform.unsupported');
    expect(draftProblem(rp, 'ready')).toBeNull();
    expect(draftProblem({ ...rp, builder: 'nixpacks', planNetwork: false, push: false })).toBeNull();
    expect(inputFrom(rp).planNetwork).toBe(true);
    expect(inputFrom({ ...rp, builder: 'dockerfile' }).planNetwork).toBe(false);
  });

  it('sends every selected platform', () => {
    const input = inputFrom({ ...emptyDraft('env-1'), platforms: ['linux/amd64', 'linux/arm64', 'linux/arm/v7'] });
    expect(input.platforms).toEqual(['linux/amd64', 'linux/arm64', 'linux/arm/v7']);
  });

  it('round-trips a stored definition through the form unchanged', () => {
    const stored: BuildDefinition = {
      id: 'd1',
      name: 'web',
      repoUrl: 'https://git.example.com/a.git',
      ref: 'main',
      gitUsername: 'bot',
      gitTokenRef: '${secret:GIT_TOKEN}',
      contextPath: 'app',
      dockerfilePath: 'Dockerfile.prod',
      builder: 'dockerfile',
      planNetwork: false,
      target: 'runtime',
      buildArgs: { A: '1', B: '${secret:B}' },
      platforms: ['linux/amd64', 'linux/arm64'],
      tagTemplates: ['latest', '{{date}}'],
      repository: 'registry.example.com/a',
      push: true,
      noCache: false,
      builderEnvironmentId: 'env-1',
      schedule: '0 4 * * 1',
      scheduleEnabled: true,
      redeployStacks: true,
      webhookConfigured: false,
      lastStatus: '',
      createdBy: 'admin',
      createdAt: '',
      updatedAt: '',
    };
    const {
      id: _id,
      webhookConfigured: _w,
      lastStatus: _l,
      createdBy: _c,
      createdAt: _ca,
      updatedAt: _u,
      ...input
    } = stored;
    expect(inputFrom(draftFrom(stored))).toEqual(input);
  });
});
