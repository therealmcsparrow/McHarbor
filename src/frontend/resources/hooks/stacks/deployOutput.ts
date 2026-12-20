// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@core/api/client';
import { assertSuccess } from '@resources/utils/api-mutation';
import { useEnvironmentStore } from '@resources/stores/environment';

import type { DeployOutputChunk, DeployRunState } from '@resources/types/stack-hooks';

/** The newest output the panel keeps; the server keeps the same amount. */
export const DEPLOY_OUTPUT_KEEP = 256 * 1024;

export type DeployOutputView = {
  text: string;
  state: DeployRunState | null;
  /** Earlier output was dropped, by the server or by the panel's own bound. */
  truncated: boolean;
  ended: boolean;
  /** The server holds no output for this deploy: it ended long ago, or another node ran it. */
  unavailable: boolean;
};

const EMPTY: DeployOutputView = { text: '', state: null, truncated: false, ended: false, unavailable: false };

/** Appends a chunk and keeps at most `keep` characters, cut at a line start where one is near. */
export function appendOutput(
  view: DeployOutputView,
  chunk: DeployOutputChunk,
  keep = DEPLOY_OUTPUT_KEEP,
): DeployOutputView {
  let text = view.text + chunk.data;
  let truncated = view.truncated || chunk.truncated;
  if (text.length > keep) {
    text = text.slice(text.length - keep);
    const nl = text.indexOf('\n');
    if (nl >= 0 && nl < 4096) text = text.slice(nl + 1);
    truncated = true;
  }
  return { ...view, text, truncated, state: chunk.state, ended: view.ended || chunk.done };
}

function parseChunk(data: string): DeployOutputChunk | null {
  try {
    return JSON.parse(data) as DeployOutputChunk;
  } catch {
    // A frame that is not JSON is not ours to show; the next one carries the state again.
    return null;
  }
}

/**
 * Follows a deploy's live output over server-sent events. The browser's EventSource resends the
 * last event id on a reconnect, which is the byte offset the server resumes at, so a dropped
 * connection neither repeats nor loses output. The stream closes once the deploy has ended.
 */
export function useDeployOutput(stackName: string | null, deployId: string | null): DeployOutputView {
  const envId = useEnvironmentStore((s) => s.currentId);
  const key = stackName && deployId ? `${stackName}/${deployId}` : null;
  // Kept with the deploy it belongs to, so switching deploys never shows the previous one's output.
  const [held, setHeld] = useState<{ key: string | null; view: DeployOutputView }>({ key: null, view: EMPTY });

  useEffect(() => {
    if (!stackName || !deployId || !key) return;
    const update = (fn: (v: DeployOutputView) => DeployOutputView) =>
      setHeld((prev) => ({ key, view: fn(prev.key === key ? prev.view : EMPTY) }));
    const params = new URLSearchParams();
    if (envId) params.set('env', envId);
    const query = params.toString();
    const source = new EventSource(
      `/api/stacks/${encodeURIComponent(stackName)}/deploys/${encodeURIComponent(deployId)}/output/stream${query ? `?${query}` : ''}`,
    );
    let received = false;
    const onChunk = (evt: MessageEvent<string>) => {
      const chunk = parseChunk(evt.data);
      if (!chunk) return;
      received = true;
      update((v) => appendOutput(v, chunk));
      if (chunk.done) source.close();
    };
    source.addEventListener('output', onChunk);
    source.addEventListener('end', onChunk);
    source.onerror = () => {
      // CONNECTING means the browser is already reconnecting from the last offset. CLOSED before any
      // frame means the server answered with an error, which for this route is "not held here".
      if (source.readyState === EventSource.CLOSED && !received) update((v) => ({ ...v, unavailable: true }));
    };
    return () => source.close();
  }, [stackName, deployId, envId, key]);

  return held.key === key ? held.view : EMPTY;
}

export function useCancelDeploy() {
  const queryClient = useQueryClient();
  const envId = useEnvironmentStore((s) => s.currentId);
  const { t } = useTranslation('stacks');
  return useMutation({
    mutationFn: ({ stackName, deployId }: { stackName: string; deployId: string }) =>
      api
        .post<DeployRunState>(
          `/stacks/${encodeURIComponent(stackName)}/deploys/${encodeURIComponent(deployId)}/cancel${envId ? `?env=${envId}` : ''}`,
        )
        .then(assertSuccess),
    meta: { success: t('deployOutput.cancelRequested'), error: t('deployOutput.cancelFailed') },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: ['stack-deploys'] });
    },
  });
}
