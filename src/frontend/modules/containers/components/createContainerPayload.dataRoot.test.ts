// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { i18n } from '../../../test/i18n';
import { DEFAULT_NETWORK } from './createContainerFormHelpers';
import { buildPayloadFromForm, defaultBindSub, type CreateContainerFormValues } from './createContainerPayload';

const t = i18n.getFixedT('en', 'containers');

function form(volumes: CreateContainerFormValues['volumes']): CreateContainerFormValues {
  return {
    image: 'nginx',
    entryName: 'web',
    ports: [],
    env: [],
    secretFileMode: false,
    volumes,
    network: DEFAULT_NETWORK,
    restart: 'no',
    autoRemove: false,
    tty: false,
    stdin: false,
    gpu: { enabled: false } as CreateContainerFormValues['gpu'],
    devices: [],
    cmd: '',
    entrypoint: '',
    workingDir: '',
    user: '',
    hostname: '',
  };
}

describe('buildPayloadFromForm with the data-root default', () => {
  it('sends a default row as a defaultBind and not as an explicit volume', () => {
    const payload = buildPayloadFromForm(
      form([
        { host: '', container: '/config', mode: 'rw', useDefault: true },
        { host: '/mnt/media', container: '/media', mode: 'ro' },
      ]),
      t,
    );
    expect(payload).toMatchObject({
      defaultBinds: [{ sub: 'config', target: '/config' }],
      volumes: [{ host: '/mnt/media', container: '/media', mode: 'ro' }],
    });
  });

  it('leaves defaultBinds out when no row uses the default', () => {
    const payload = buildPayloadFromForm(form([{ host: '/a', container: '/b', mode: 'rw' }]), t);
    expect(payload).not.toHaveProperty('defaultBinds');
  });

  it('asks for the container path of a default row', () => {
    expect(buildPayloadFromForm(form([{ host: '', container: '', mode: 'rw', useDefault: true }]), t)).toEqual({
      error: 'A container path is required.',
    });
  });

  it('derives a distinct sub folder from the container path', () => {
    expect(defaultBindSub('/config')).toBe('config');
    expect(defaultBindSub('/var/lib/data/')).toBe('var-lib-data');
    expect(defaultBindSub('/')).toBe('data');
  });
});
