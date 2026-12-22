// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from './server';

const bytes = (text: string) => new TextEncoder().encode(text).buffer;

/** Gives jsdom a browser that can use passkeys on this address; returns the two credential prompts. */
export function stubPasskeys(address = window.location.origin) {
  const credential = (response: Record<string, unknown>) => ({
    id: 'Y3JlZA',
    rawId: bytes('cred'),
    type: 'public-key',
    response: { clientDataJSON: bytes('client'), ...response },
  });
  const create = vi.fn(async (_options: CredentialCreationOptions) =>
    credential({ attestationObject: bytes('object'), getTransports: () => ['internal'] }),
  );
  const get = vi.fn(async (_options: CredentialRequestOptions) =>
    credential({ authenticatorData: bytes('auth'), signature: bytes('sig'), userHandle: bytes('user') }),
  );
  vi.stubGlobal('PublicKeyCredential', class {});
  vi.stubGlobal('isSecureContext', true);
  Object.defineProperty(navigator, 'credentials', { configurable: true, value: { create, get } });
  server.use(
    http.get('*/api/auth/passkey/status', () => HttpResponse.json({ success: true, data: { origin: address } })),
    http.post('*/api/passkeys/step-up/begin', () => HttpResponse.json({ success: true, data: requestOptions })),
    http.post('*/api/passkeys/step-up/finish', () => HttpResponse.json({ success: true, data: { proof: 'pk_proof' } })),
  );
  return { create, get };
}

/** What the server sends to sign with a passkey; the challenge is base64url for "a?>b". */
export const requestOptions = { publicKey: { challenge: 'YT8-Yg', rpId: 'localhost', userVerification: 'required' } };

export const creationOptions = {
  publicKey: {
    challenge: 'YT8-Yg',
    rp: { id: 'localhost', name: 'McHarbor' },
    user: { id: 'dXNlcg', name: 'admin', displayName: 'Admin' },
    pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
    excludeCredentials: [{ type: 'public-key', id: 'b2xk' }],
  },
};
