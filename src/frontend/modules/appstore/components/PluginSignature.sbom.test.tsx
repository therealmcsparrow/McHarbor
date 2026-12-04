// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { PluginSignatureIcon } from './PluginSignature';
import { nextCatalogPoll, SBOM_MAX_POLLS } from '../hooks/usePlugins';
import type { PluginEntry, SbomState } from '../types/plugins';
import { renderWithProviders } from '../../../test/render';

function mount(signed: boolean, sbomState?: SbomState) {
  renderWithProviders(<PluginSignatureIcon signed={signed} sbomState={sbomState} />);
  return screen.getByText(/./, { selector: 'span.sr-only' }).parentElement as HTMLElement;
}

describe('PluginSignatureIcon SBOM state', () => {
  it('says the host verified it, and that the tarball and SBOM are signed separately', () => {
    const el = mount(true, 'verified');
    expect(el).toHaveAttribute('data-sbom-state', 'verified');
    expect(el).toHaveAttribute('title', expect.stringContaining('Verified by your McHarbor host'));
    expect(el).toHaveAttribute('title', expect.stringContaining('Its SBOM has a separate signature'));
    expect(el.className).toContain('text-success');
  });

  it('warns, in words, when the host could not verify the SBOM', () => {
    const el = mount(true, 'invalid');
    expect(el).toHaveAttribute('title', "Your McHarbor host could not verify this release's SBOM.");
    expect(el.className).toContain('text-warning');
  });

  it('shows a quiet muted shield while the check runs, with no spinner', () => {
    const el = mount(true, 'pending');
    expect(el).toHaveAttribute('title', 'Checking');
    expect(el.className).toContain('text-muted-foreground');
    expect(el.querySelector('.animate-spin')).toBeNull();
  });

  it('fades the change in 200 ms and not at all under reduced motion', () => {
    const el = mount(true, 'verified');
    expect(el.className).toContain('duration-200');
    expect(el.className).toContain('motion-reduce:transition-none');
  });

  it('keeps today icon for an unverified or absent SBOM, and for an unsigned release', () => {
    expect(mount(true, 'unverified')).toHaveAttribute('title', 'Verified against a trusted signing key.');
  });

  it.each(['verified', 'pending', 'invalid'] as const)(
    'never lets an unsigned release with a %s SBOM read as anything but unsigned',
    (sbomState) => {
      const el = mount(false, sbomState);
      expect(el).toHaveAttribute('data-sbom-state', 'unsigned');
      expect(el).toHaveAttribute('title', 'No verified signature from a trusted key. Install at your own risk.');
      expect(el).not.toHaveAttribute('title', expect.stringContaining('Verified by your McHarbor host'));
      expect(el.className).toContain('text-warning');
    },
  );
});

describe('nextCatalogPoll', () => {
  const pending = [{ slug: 'a', sbom_state: 'pending' }] as PluginEntry[];
  it('polls every 2 s while something is pending, at most five times', () => {
    expect(nextCatalogPoll(pending, 0)).toBe(2000);
    expect(nextCatalogPoll(pending, SBOM_MAX_POLLS - 1)).toBe(2000);
    expect(nextCatalogPoll(pending, SBOM_MAX_POLLS)).toBe(false);
  });
  it('stops when nothing is pending', () => {
    expect(nextCatalogPoll([{ slug: 'a', sbom_state: 'verified' }] as PluginEntry[], 0)).toBe(false);
    expect(nextCatalogPoll(undefined, 0)).toBe(false);
  });
});
