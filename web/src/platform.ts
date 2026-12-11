// The browser side of core's ports: WebAuthn, storage, user agent.

import {
  WebAuthnAbortService,
  startAuthentication,
  startRegistration,
  type PublicKeyCredentialCreationOptionsJSON,
  type PublicKeyCredentialRequestOptionsJSON,
} from '@simplewebauthn/browser';
import { WebAuthnCancelled, WebAuthnExists, memoryStorage, type Platform, type PublicKeyCredentialJSON, type StoragePort } from '@erid/core';

function cancelled(e: unknown): boolean {
  const name = (e as { name?: string; cause?: { name?: string } })?.name;
  const cause = (e as { cause?: { name?: string } })?.cause?.name;
  return name === 'NotAllowedError' || name === 'AbortError' || cause === 'NotAllowedError' || cause === 'AbortError';
}

async function wrap(p: Promise<unknown>): Promise<PublicKeyCredentialJSON> {
  try {
    return (await p) as PublicKeyCredentialJSON;
  } catch (e) {
    if (cancelled(e)) throw new WebAuthnCancelled();
    const name = (e as { name?: string })?.name;
    const code = (e as { code?: string })?.code;
    if (name === 'InvalidStateError' || code === 'ERROR_AUTHENTICATOR_PREVIOUSLY_REGISTERED') throw new WebAuthnExists();
    throw e;
  }
}

function webStorage(kind: 'local' | 'session'): StoragePort {
  try {
    const s = kind === 'local' ? window.localStorage : window.sessionStorage;
    const probe = '__erid';
    s.setItem(probe, '1');
    s.removeItem(probe);
    return {
      get: (k) => s.getItem(k),
      set: (k, v) => s.setItem(k, v),
      remove: (k) => s.removeItem(k),
    };
  } catch {
    return memoryStorage();
  }
}

export function browserPlatform(): Platform {
  return {
    webauthn: {
      create: (publicKey) =>
        wrap(startRegistration({ optionsJSON: publicKey as unknown as PublicKeyCredentialCreationOptionsJSON })),
      get: (publicKey) =>
        wrap(startAuthentication({ optionsJSON: publicKey as unknown as PublicKeyCredentialRequestOptionsJSON })),
      cancel: () => WebAuthnAbortService.cancelCeremony(),
    },
    storage: webStorage('local'),
    session: webStorage('session'),
    userAgent: navigator.userAgent,
  };
}
