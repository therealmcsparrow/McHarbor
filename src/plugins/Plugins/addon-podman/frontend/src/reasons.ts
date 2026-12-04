// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** The server's refusal reasons, mapped to literal keys so every one is checkable. */
export const REASON_KEYS: Record<string, string> = {
  'podman.not_podman': 'unavailable.notPodman',
  'podman.agent_unsupported': 'unavailable.agent',
  'podman.agent_outdated': 'unavailable.agentOutdated',
  'podman.agent_no_socket': 'unavailable.agentNoSocket',
  'podman.agent_offline': 'unavailable.agentOffline',
  'podman.transport_unsupported': 'unavailable.transport',
  'podman.quadlets_need_agent': 'unavailable.quadletsNeedAgent',
  'podman.quadlets_unsupported': 'unavailable.quadletsUnsupported',
};
