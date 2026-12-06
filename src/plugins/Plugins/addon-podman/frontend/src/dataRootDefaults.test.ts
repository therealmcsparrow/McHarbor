// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import { kubeDefaultPath, kubeTemplate, quadletDefaultPath, quadletTemplate } from './dataRootDefaults';

describe('podman data-root defaults', () => {
  it('lays a pod out as <root>/<pod>/<container>/data', () => {
    expect(kubeDefaultPath('/srv/data/', 'web', 'app')).toBe('/srv/data/web/app/data');
    expect(kubeDefaultPath('/srv/data', 'web', '')).toBeNull();
    expect(kubeDefaultPath('', 'web', 'app')).toBeNull();
    expect(kubeDefaultPath('/srv/data', 'We b', 'app')).toBeNull();
  });

  it('lays a quadlet out under its unit name', () => {
    expect(quadletDefaultPath('/srv/data', 'web.container')).toBe('/srv/data/web/web/data');
    expect(quadletDefaultPath('/srv/data', 'shared.pod')).toBe('/srv/data/shared/data');
    expect(quadletDefaultPath('/srv/data', 'site.kube')).toBeNull();
    expect(quadletDefaultPath('/srv/data', 'web')).toBeNull();
    expect(quadletDefaultPath('', 'web.container')).toBeNull();
  });

  it('mounts the default folder at /data in the unit template', () => {
    expect(quadletTemplate('web.container', '/srv/data/web/web/data')).toBe(
      '[Container]\nImage=\nVolume=/srv/data/web/web/data:/data\n',
    );
    expect(quadletTemplate('shared.pod', '/srv/data/shared/data')).toBe('[Pod]\nVolume=/srv/data/shared/data:/data\n');
    expect(quadletTemplate('site.kube', '/srv/data/site/data')).toBe('');
  });

  it('mounts the default folder through a hostPath in the pod template', () => {
    const yaml = kubeTemplate('web', 'app', '/srv/data/web/app/data');
    expect(yaml).toContain('  name: web\n');
    expect(yaml).toContain('  - name: app\n');
    expect(yaml).toContain('      path: /srv/data/web/app/data\n');
    expect(yaml).toContain('      mountPath: /data\n');
  });
});
