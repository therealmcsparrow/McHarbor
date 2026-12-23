// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { TooltipProvider } from '@resources/components/ui/Tooltip';
import type { ComputeImage } from '../types';
import { ImageDialogs } from './ImageDialogs';

vi.mock('@resources/hooks/usePermissionGate', () => ({
  usePermissionGate: () => ({ allowed: true, denied: false, reason: '' }),
}));

const image = (cache: Partial<NonNullable<ComputeImage['cache']>>) =>
  ({
    id: 'img-nixos',
    displayName: 'NixOS 26.11',
    sourceUrl: 'https://example.org/n.iso',
    cache: { state: 'held', environmentId: 'env-1', ...cache },
  }) as ComputeImage;

function open(held: ComputeImage) {
  const fetchImage = { mutate: vi.fn() };
  const evict = { mutate: vi.fn() };
  const onCloseHeld = vi.fn();
  render(
    <TooltipProvider>
      <ImageDialogs
        environmentId="env-1"
        uploading={false}
        onCloseUpload={vi.fn()}
        unverified={null}
        onCloseUnverified={vi.fn()}
        held={held}
        onCloseHeld={onCloseHeld}
        evicting={null}
        onCloseEvict={vi.fn()}
        fetchImage={fetchImage as never}
        evict={evict as never}
      />
    </TooltipProvider>,
  );
  return { fetchImage, evict, onCloseHeld };
}

describe('the question about an image without a valid checksum', () => {
  it('shows both checksums and accepts exactly the bytes it showed', async () => {
    const { fetchImage, onCloseHeld } = open(
      image({ holdReason: 'checksum_mismatch', expectedChecksum: 'published', actualChecksum: 'actual' }),
    );
    expect(screen.getByText('published')).toBeInTheDocument();
    expect(screen.getByText('actual')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Keep using it' }));
    expect(fetchImage.mutate).toHaveBeenCalledWith({
      imageId: 'img-nixos',
      environmentId: 'env-1',
      acknowledgeUnverified: true,
      acceptChecksum: 'actual',
    });
    expect(onCloseHeld).toHaveBeenCalled();
  });

  it('removes the held download when the answer is no', async () => {
    const { fetchImage, evict } = open(image({ holdReason: 'checksum_mismatch', actualChecksum: 'actual' }));
    await userEvent.click(screen.getByRole('button', { name: 'Do not use it' }));
    expect(evict.mutate).toHaveBeenCalledWith({ imageId: 'img-nixos', environmentId: 'env-1' });
    expect(fetchImage.mutate).not.toHaveBeenCalled();
  });

  it('says why when the checksum could not be read', () => {
    open(image({ holdReason: 'checksum_missing', lastError: 'HTTP 404' }));
    expect(screen.getByText('No valid checksum found')).toBeInTheDocument();
    expect(screen.getByText('HTTP 404')).toBeInTheDocument();
  });
});
