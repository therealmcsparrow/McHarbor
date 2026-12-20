// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { beforeAll, describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { i18n } from '../../../../../../../frontend/test/i18n';
import gitopsBundle from '../../../../i18n/en/gitops.json';
import { ArgoStatusText } from './ArgoStatusText';

beforeAll(() => {
  i18n.addResourceBundle('en', 'kubernetes', gitopsBundle, true, true);
});

describe('ArgoStatusText', () => {
  it('translates the Argo CD statuses it knows and shows an unknown one as it arrived', () => {
    render(
      <>
        <span>
          <ArgoStatusText group="sync" value="OutOfSync" />
        </span>
        <span>
          <ArgoStatusText group="health" value="Missing" />
        </span>
        <span>
          <ArgoStatusText group="phase" value="FutureState" />
        </span>
      </>,
    );
    expect(screen.getByText('Out of sync')).toBeInTheDocument();
    expect(screen.getByText('Missing')).toBeInTheDocument();
    expect(screen.getByText('FutureState')).toBeInTheDocument();
    expect(screen.queryByText('OutOfSync')).toBeNull();
  });
});
