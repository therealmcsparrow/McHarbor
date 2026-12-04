// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act } from 'react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '../../../../../../frontend/test/i18n';
import { grantPermissions } from '../../../../../../frontend/test/permissions';
import { renderWithProviders } from '../../../../../../frontend/test/render';
import podmanBundle from '../../../i18n/en/podman.json';
import { setNavSearch } from '../nav';
import PodmanPage from './PodmanPage';

// The page's data hooks are stubbed: this test is about the ?pod= link, and the bundle
// directory cannot resolve the host's msw or testing-library copies.
vi.mock('../hooks/usePodman', () => {
  const query = (data: unknown) => ({
    data,
    isLoading: false,
    isFetching: false,
    error: null,
    refetch: () => Promise.resolve(),
  });
  const mutation = () => ({ mutate: () => undefined, mutateAsync: () => Promise.resolve(), isPending: false });
  return {
    usePodmanStatus: () => query({ podman: true, apiVersion: '5.2.0' }),
    usePods: () => query([]),
    useGeneratedKube: () => query(undefined),
    usePodAction: mutation,
    useRemovePod: mutation,
    usePlayKube: mutation,
    useDownKube: mutation,
  };
});

beforeAll(() => {
  i18n.addResourceBundle('en', 'podman', podmanBundle, true, true);
});

beforeEach(() => {
  grantPermissions('*');
});

describe('PodmanPage ?pod= link', () => {
  it('filters by the linked pod on mount and follows a later navigation', async () => {
    setNavSearch('?pod=web');
    const view = renderWithProviders(<PodmanPage />);
    const search = (await view.findByPlaceholderText('Search pods or containers')) as HTMLInputElement;
    expect(search.value).toBe('web');

    act(() => setNavSearch('?pod=db'));
    await vi.waitFor(() => expect(search.value).toBe('db'));
  });
});
