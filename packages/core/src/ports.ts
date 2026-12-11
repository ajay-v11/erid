// Platform pieces core needs but must not implement itself (they are
// browser or native APIs). The web app passes them in through CoreProvider.

import type { PublicKeyCredentialJSON } from './api/client';

export interface WebAuthnPort {
  /** navigator.credentials.create() with the server's `publicKey` options (JSON form). */
  create(publicKey: Record<string, unknown>): Promise<PublicKeyCredentialJSON>;
  /** navigator.credentials.get() with the server's `publicKey` options (JSON form). */
  get(publicKey: Record<string, unknown>): Promise<PublicKeyCredentialJSON>;
  /** Abort a running ceremony. */
  cancel(): void;
}

/** Thrown by a WebAuthnPort when the person cancelled or the prompt timed out. */
export class WebAuthnCancelled extends Error {
  constructor() {
    super('passkey prompt cancelled');
    this.name = 'WebAuthnCancelled';
  }
}

/** Small key-value storage (localStorage on the web). */
export interface StoragePort {
  get(key: string): string | null;
  set(key: string, value: string): void;
  remove(key: string): void;
}

export interface Platform {
  webauthn: WebAuthnPort;
  /** Survives a restart (device facts). */
  storage: StoragePort;
  /** Lives for this tab only (setup progress). */
  session: StoragePort;
  /** The user agent string of this client, for "This phone" vs "This computer". */
  userAgent: string;
  now?: () => number;
}

export function memoryStorage(): StoragePort {
  const m = new Map<string, string>();
  return {
    get: (k) => m.get(k) ?? null,
    set: (k, v) => void m.set(k, v),
    remove: (k) => void m.delete(k),
  };
}

/** Thrown by a WebAuthnPort when this authenticator already holds a passkey for Erid. */
export class WebAuthnExists extends Error {
  constructor() {
    super('this authenticator already has a passkey for Erid');
    this.name = 'WebAuthnExists';
  }
}
