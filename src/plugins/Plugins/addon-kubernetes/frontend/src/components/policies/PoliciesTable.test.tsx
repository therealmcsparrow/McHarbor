// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll, describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { badgeVariants } from '@resources/components/ui/Badge';
import { i18n } from '../../../../../../../frontend/test/i18n';
import policiesBundle from '../../../../i18n/en/policies.json';
import type { NamespacePolicy } from '../../policy-types';
import { PoliciesTable } from './PoliciesTable';

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', policiesBundle, true, true);
});

function namespace(state: NamespacePolicy['state']): NamespacePolicy {
  return {
    name: 'shop',
    system: false,
    labels: {},
    pods: 1,
    level: 'baseline',
    currentLevel: 'baseline',
    currentViolations: [],
    targetViolations: [],
    coverage: { ingressDefaultDeny: false, egressDefaultDeny: false },
    packs: ['default-deny'],
    drift: [],
    state,
  };
}

function badgeOf(text: string): HTMLElement {
  const badge = screen.getByText(text).closest('div');
  if (!badge) throw new Error(`no badge around ${text}`);
  return badge;
}

describe('PoliciesTable state badge', () => {
  it('draws an in-flight apply as in progress and a failed apply as destructive', () => {
    const noop = () => undefined;
    const { rerender } = render(
      <PoliciesTable namespaces={[namespace('applying')]} onDetails={noop} onApply={noop} onRevert={noop} />,
    );
    expect(badgeOf('Applying').className).toBe(badgeVariants({ variant: 'info' }));
    expect(badgeOf('Applying').className).not.toBe(badgeVariants({ variant: 'destructive' }));

    rerender(<PoliciesTable namespaces={[namespace('failed')]} onDetails={noop} onApply={noop} onRevert={noop} />);
    expect(badgeOf('Apply failed').className).toBe(badgeVariants({ variant: 'destructive' }));
  });
});
