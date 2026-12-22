// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

/** WebAuthn options as the server sends them: every binary field is base64url text. */
type DescriptorJSON = { id: string; type: 'public-key'; transports?: AuthenticatorTransport[] };
export type CreationOptionsJSON = {
  publicKey: Omit<PublicKeyCredentialCreationOptions, 'challenge' | 'user' | 'excludeCredentials'> & {
    challenge: string;
    user: { id: string; name: string; displayName: string };
    excludeCredentials?: DescriptorJSON[];
  };
};
export type RequestOptionsJSON = {
  publicKey: Omit<PublicKeyCredentialRequestOptions, 'challenge' | 'allowCredentials'> & {
    challenge: string;
    allowCredentials?: DescriptorJSON[];
  };
};

/** The user closed the browser's prompt, or let it run out. Not a failure worth an error message. */
export class PasskeyCancelled extends Error {}

function decode(text: string): Uint8Array<ArrayBuffer> {
  const raw = atob(text.replaceAll('-', '+').replaceAll('_', '/'));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

function encode(buffer: ArrayBuffer): string {
  const raw = Array.from(new Uint8Array(buffer), (b) => String.fromCharCode(b)).join('');
  return btoa(raw).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
}

const descriptors = (list: DescriptorJSON[] | undefined) => list?.map((d) => ({ ...d, id: decode(d.id) }));

/** Whether this browser can use passkeys here; they need https, except on localhost. */
export function passkeysSupported(): boolean {
  return typeof window !== 'undefined' && window.isSecureContext && typeof window.PublicKeyCredential === 'function';
}

async function ask(run: () => Promise<Credential | null>): Promise<PublicKeyCredential> {
  try {
    const credential = await run();
    if (credential) return credential as PublicKeyCredential;
  } catch (err) {
    if (!(err instanceof DOMException) || (err.name !== 'NotAllowedError' && err.name !== 'AbortError')) throw err;
  }
  throw new PasskeyCancelled('cancelled');
}

/** Makes a new passkey on this device and returns what the server needs to verify it. */
export async function createPasskey({ publicKey }: CreationOptionsJSON) {
  const credential = await ask(() =>
    navigator.credentials.create({
      publicKey: {
        ...publicKey,
        challenge: decode(publicKey.challenge),
        user: { ...publicKey.user, id: decode(publicKey.user.id) },
        excludeCredentials: descriptors(publicKey.excludeCredentials),
      },
    }),
  );
  const response = credential.response as AuthenticatorAttestationResponse;
  return {
    id: credential.id,
    rawId: encode(credential.rawId),
    type: credential.type,
    response: {
      clientDataJSON: encode(response.clientDataJSON),
      attestationObject: encode(response.attestationObject),
      transports: response.getTransports?.() ?? [],
    },
  };
}

/** Signs a challenge with one of the user's passkeys. */
export async function signWithPasskey({ publicKey }: RequestOptionsJSON) {
  const credential = await ask(() =>
    navigator.credentials.get({
      publicKey: {
        ...publicKey,
        challenge: decode(publicKey.challenge),
        allowCredentials: descriptors(publicKey.allowCredentials),
      },
    }),
  );
  const response = credential.response as AuthenticatorAssertionResponse;
  return {
    id: credential.id,
    rawId: encode(credential.rawId),
    type: credential.type,
    response: {
      clientDataJSON: encode(response.clientDataJSON),
      authenticatorData: encode(response.authenticatorData),
      signature: encode(response.signature),
      userHandle: response.userHandle ? encode(response.userHandle) : undefined,
    },
  };
}
