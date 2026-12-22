// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AgentDockerImage, AgentTokenDialog, copyAgentText } from './AgentTokenDialog';

const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  success: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value });
}

function renderDialog() {
  render(<AgentTokenDialog open onOpenChange={vi.fn()} token="agt_test" serverUrl="https://mcharbor.example.test" />);
}

async function openDockerTab(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('tab', { name: 'Docker run' }));
}

describe('AgentTokenDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    Object.defineProperty(window, 'isSecureContext', { configurable: true, value: true });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('loads the agent image from McHarbor in the Docker install command', async () => {
    const user = userEvent.setup();
    renderDialog();
    await openDockerTab(user);

    const dockerCommand = screen.getByText((content) => content.includes('docker run -d')).textContent ?? '';

    expect(dockerCommand).toContain(AgentDockerImage);
    expect(dockerCommand).toContain("TOKEN='agt_test'");
    expect(dockerCommand).toContain('Authorization: Bearer $TOKEN');
    expect(dockerCommand).toContain('https://mcharbor.example.test/api/agent/image/linux/');
    expect(dockerCommand).not.toContain('ghcr.io');
    expect(dockerCommand).not.toContain('docker pull');
    expect(dockerCommand).toContain('MCHARBOR_URL=https://mcharbor.example.test');
    // The image's entrypoint is an init, so the agent has to be named.
    expect(dockerCommand).toMatch(/--entrypoint \/usr\/local\/bin\/mcharbor-agent .* token seal --stdin/);
    expect(dockerCommand).not.toMatch(/\s+mcharbor-agent\s*$/);
  });

  it('puts the token in no environment variable, unit file or compose service', async () => {
    const user = userEvent.setup();
    renderDialog();
    const seen: string[] = [];
    for (const tab of ['Docker run', 'Compose', 'Binary']) {
      await user.click(screen.getByRole('tab', { name: tab }));
      seen.push(...Array.from(document.querySelectorAll('pre, code'), (el) => el.textContent ?? ''));
    }
    const all = seen.join('\n');
    expect(all).toContain('file: ./mcharbor_agent_token');
    expect(all).toContain('[Service]');
    expect(all).not.toContain('MCHARBOR_AGENT_TOKEN');
    // Every place that still holds the token hands it to the agent, a file or a shell variable.
    for (const line of all.split('\n').filter((l) => l.includes('agt_test'))) {
      expect(line.trim()).toMatch(
        /^(TOKEN='agt_test'|#? *\(umask 077; printf|printf '%s' 'agt_test' \| mcharbor-agent token seal|agt_test$)/,
      );
    }
  });

  it('copies the generated token from the dialog', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    setClipboard({ writeText });
    renderDialog();

    await user.click(screen.getAllByRole('button', { name: 'Copy token' })[0]!);

    await waitFor(() => expect(writeText).toHaveBeenCalledWith('agt_test'));
    expect(toastMock.success).toHaveBeenCalledWith('Copied to clipboard');
  });

  it('copies the published Docker command from the dialog', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    const user = userEvent.setup();
    setClipboard({ writeText });
    renderDialog();
    await openDockerTab(user);

    await user.click(screen.getByRole('button', { name: 'Copy Docker command' }));

    await waitFor(() => {
      const copiedCommand = writeText.mock.calls[0]?.[0] as string | undefined;
      expect(copiedCommand).toContain(AgentDockerImage);
      expect(copiedCommand).not.toMatch(/\s+mcharbor-agent\s*$/);
    });
    expect(toastMock.success).toHaveBeenCalledWith('Copied to clipboard');
  });

  it('reports the clipboard API as unsupported when it is missing', async () => {
    setClipboard(undefined);

    await expect(copyAgentText('fallback text')).resolves.toEqual({ ok: false, reason: 'unsupported' });
  });

  it('opens the manual copy dialog when the clipboard refuses', async () => {
    const user = userEvent.setup();
    setClipboard({ writeText: vi.fn().mockRejectedValue(new Error('denied')) });
    renderDialog();

    await user.click(screen.getAllByRole('button', { name: 'Copy token' })[0]!);

    expect(await screen.findByText((content) => content.startsWith('Copy manually'))).toBeInTheDocument();
    expect(toastMock.success).not.toHaveBeenCalled();
  });
});
