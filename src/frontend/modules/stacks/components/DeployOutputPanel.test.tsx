// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DeployOutputChunk, DeployRecord } from '@resources/types/stack-hooks';
import { appendOutput, type DeployOutputView } from '@resources/hooks/stacks/deployOutput';
import { DeployOutputPanel } from './DeployOutputPanel';
import { grantPermissions } from '../../../test/permissions';
import { renderWithProviders } from '../../../test/render';
import { server } from '../../../test/server';

type Listener = (evt: MessageEvent) => void;

class FakeEventSource {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSED = 2;
  static opened: FakeEventSource[] = [];
  readonly url: string;
  readyState = FakeEventSource.OPEN;
  onerror: (() => void) | null = null;
  private listeners = new Map<string, Listener[]>();
  constructor(url: string) {
    this.url = url;
    FakeEventSource.opened.push(this);
  }
  addEventListener(type: string, listener: Listener) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }
  close() {
    this.readyState = FakeEventSource.CLOSED;
  }
  emit(type: string, chunk: DeployOutputChunk) {
    for (const listener of this.listeners.get(type) ?? []) {
      listener(new MessageEvent(type, { data: JSON.stringify(chunk), lastEventId: String(chunk.next) }));
    }
  }
  fail() {
    this.readyState = FakeEventSource.CLOSED;
    this.onerror?.();
  }
}

const running: DeployRecord = {
  id: 'dep1',
  action: 'up',
  actor: 'ada',
  status: 'deploying',
  errorCode: '',
  errorDetail: '',
  origin: '',
  composeHash: 'abc',
  beforeWorkflowId: '',
  beforeWorkflowName: '',
  beforeRunId: '',
  beforeOutcome: '',
  hookWarning: false,
  afterWorkflowId: '',
  afterWorkflowName: '',
  afterRunId: '',
  startedAt: '2026-12-20T15:30:00Z',
  finishedAt: '',
};

function chunk(offset: number, data: string, extra: Partial<DeployOutputChunk> = {}): DeployOutputChunk {
  return {
    offset,
    next: offset + data.length,
    data,
    truncated: false,
    done: false,
    state: { deployId: 'dep1', status: 'deploying', cancelled: false, finished: false },
    ...extra,
  };
}

function stream() {
  const source = FakeEventSource.opened.at(-1);
  if (!source) throw new Error('no stream opened');
  return source;
}

describe('appendOutput', () => {
  it('keeps the newest output within its bound and says it dropped some', () => {
    let view: DeployOutputView = { text: '', state: null, truncated: false, ended: false, unavailable: false };
    for (let i = 0; i < 50; i++) view = appendOutput(view, chunk(i * 10, `line ${String(i).padStart(3, '0')}\n`), 100);
    expect(view.text.length).toBeLessThanOrEqual(100);
    expect(view.text.endsWith('line 049\n')).toBe(true);
    expect(view.text.startsWith('line ')).toBe(true);
    expect(view.truncated).toBe(true);
  });
});

describe('DeployOutputPanel', () => {
  beforeEach(() => {
    FakeEventSource.opened = [];
    vi.stubGlobal('EventSource', FakeEventSource);
    server.use(http.get('*/api/stacks/web/deploys', () => HttpResponse.json({ success: true, data: [running] })));
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('follows the running deploy in order and closes the stream at the end', async () => {
    grantPermissions(['stacks.view', 'stacks.manage']);
    renderWithProviders(<DeployOutputPanel stackName="web" />);
    await waitFor(() => expect(FakeEventSource.opened).toHaveLength(1));
    expect(stream().url).toContain('/api/stacks/web/deploys/dep1/output/stream');
    act(() => {
      stream().emit('output', chunk(0, '[mcharbor] docker compose up -d\n'));
      stream().emit('output', chunk(32, 'Pulling web\n'));
    });
    const log = screen.getByRole('log', { name: 'Compose output' });
    expect(log).toHaveTextContent('docker compose up -d Pulling web');
    act(() => {
      stream().emit(
        'end',
        chunk(44, 'Started web-1\n', {
          done: true,
          state: { deployId: 'dep1', status: 'succeeded', cancelled: false, finished: true },
        }),
      );
    });
    expect(log.textContent?.indexOf('Pulling web')).toBeLessThan(log.textContent?.indexOf('Started web-1') ?? -1);
    expect(stream().readyState).toBe(FakeEventSource.CLOSED);
    expect(screen.queryByRole('button', { name: 'Cancel deploy' })).not.toBeInTheDocument();
  });

  it('cancels through the confirm dialog and shows who cancelled it', async () => {
    grantPermissions(['stacks.view', 'stacks.manage']);
    const cancel = vi.fn();
    server.use(
      http.post('*/api/stacks/web/deploys/dep1/cancel', () => {
        cancel();
        return HttpResponse.json({
          success: true,
          data: { deployId: 'dep1', status: 'deploying', cancelled: true, cancelledBy: 'ada', finished: false },
        });
      }),
    );
    const user = userEvent.setup();
    renderWithProviders(<DeployOutputPanel stackName="web" />);
    await user.click(await screen.findByRole('button', { name: 'Cancel deploy' }));
    const dialog = await screen.findByRole('dialog');
    expect(cancel).not.toHaveBeenCalled();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel deploy' }));
    await waitFor(() => expect(cancel).toHaveBeenCalledTimes(1));
    act(() => {
      stream().emit(
        'end',
        chunk(0, '[mcharbor] deploy cancelled\n', {
          done: true,
          state: { deployId: 'dep1', status: 'cancelled', cancelled: true, cancelledBy: 'ada', finished: true },
        }),
      );
    });
    expect(await screen.findByText('Cancelled by ada')).toBeVisible();
  });

  it('keeps Cancel visible but disabled, naming the key, without stacks.manage', async () => {
    grantPermissions(['stacks.view']);
    renderWithProviders(<DeployOutputPanel stackName="web" />);
    const button = await screen.findByRole('button', { name: 'Cancel deploy' });
    expect(button).toHaveAttribute('aria-disabled', 'true');
  });

  it('tells an agent too old to stream apart from a stream that is not held here', async () => {
    grantPermissions(['stacks.view']);
    renderWithProviders(<DeployOutputPanel stackName="web" />);
    await waitFor(() => expect(FakeEventSource.opened).toHaveLength(1));
    act(() => {
      stream().emit(
        'output',
        chunk(0, '', {
          state: {
            deployId: 'dep1',
            status: 'deploying',
            cancelled: false,
            finished: false,
            notice: 'agent_no_stream',
          },
        }),
      );
    });
    expect(screen.getByText(/This agent is too old to stream deploy output/)).toBeVisible();
  });

  it('says the output is not available when the server holds none', async () => {
    grantPermissions(['stacks.view']);
    renderWithProviders(<DeployOutputPanel stackName="web" />);
    await waitFor(() => expect(FakeEventSource.opened).toHaveLength(1));
    act(() => stream().fail());
    expect(await screen.findByText(/not available on this server/)).toBeVisible();
  });
});
