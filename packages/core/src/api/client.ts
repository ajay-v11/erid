import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type Schemas = components['schemas'];
export type DeviceState = Schemas['DeviceState'];
export type Device = Schemas['Device'];
export type Methods = Schemas['Methods'];
export type Passkey = Schemas['Passkey'];
export type SetupWindow = Schemas['SetupState'];
export type TotpEnrollment = Schemas['TotpEnrollment'];
export type ErrorCode = Schemas['ErrorCode'];
export type PublicKeyCredentialJSON = Schemas['PublicKeyCredentialJSON'];
export type WebAuthnOptions = Schemas['WebAuthnOptions'];

/** An error response from the API, in the `Error` shape. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode;
  readonly triesLeft?: number;
  readonly retryAfterSeconds?: number;

  constructor(status: number, body: Partial<Schemas['Error']> | undefined) {
    super(body?.message ?? `HTTP ${status}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = body?.error ?? 'internal';
    this.triesLeft = body?.triesLeft;
    this.retryAfterSeconds = body?.retryAfterSeconds;
  }
}

export function isApiError(err: unknown, code?: ErrorCode): err is ApiError {
  return err instanceof ApiError && (code === undefined || err.code === code);
}

type Result<T> = { data?: T; error?: unknown; response: Response };

async function unwrap<T>(p: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await p;
  if (!response.ok) {
    throw new ApiError(response.status, (error ?? undefined) as Partial<Schemas['Error']> | undefined);
  }
  return data as T;
}

const empty = {} as Schemas['Empty'];

export interface ApiOptions {
  /** '' for same origin (the default). */
  baseUrl?: string;
  fetch?: typeof globalThis.fetch;
}

/** Auth plus the other Erid modules, using the same fetch configuration. */
export function createApi(opts: ApiOptions = {}) {
  const c = createClient<paths>({
    baseUrl: opts.baseUrl ?? '',
    fetch: opts.fetch,
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
  });
  return {
    journal: createJournalApi(opts),
    getDevice: () => unwrap(c.GET('/api/auth/device')),
    createDevice: () => unwrap(c.POST('/api/auth/device', { body: empty })),

    passkeyBegin: () => unwrap(c.POST('/api/auth/passkey/begin', { body: empty })),
    passkeyFinish: (cred: PublicKeyCredentialJSON) => unwrap(c.POST('/api/auth/passkey/finish', { body: cred })),
    password: (password: string, code: string) => unwrap(c.POST('/api/auth/password', { body: { password, code } })),

    setupRedeem: (code: string) => unwrap(c.POST('/api/auth/setup/redeem', { body: { code } })),
    setupPasskeyBegin: () => unwrap(c.POST('/api/auth/setup/passkey/begin', { body: empty })),
    setupPasskeyFinish: (cred: PublicKeyCredentialJSON) =>
      unwrap(c.POST('/api/auth/setup/passkey/finish', { body: cred })),
    setupPassword: (password: string) => unwrap(c.POST('/api/auth/setup/password', { body: { password } })),
    setupTotp: () => unwrap(c.POST('/api/auth/setup/totp', { body: empty })),
    setupConfirm: (code: string) => unwrap(c.POST('/api/auth/setup/confirm', { body: { code } })),

    devices: () => unwrap(c.GET('/api/auth/devices')),
    signOutDevice: (id: number) =>
      unwrap(c.POST('/api/auth/devices/{id}/signout', { params: { path: { id } }, body: empty })),
    signOut: () => unwrap(c.POST('/api/auth/signout', { body: empty })),
    signOutEverywhere: () => unwrap(c.POST('/api/auth/signout-all', { body: empty })),
    methods: () => unwrap(c.GET('/api/auth/methods')),
    addPasskeyBegin: () => unwrap(c.POST('/api/auth/passkeys/begin', { body: empty })),
    addPasskeyFinish: (cred: PublicKeyCredentialJSON) => unwrap(c.POST('/api/auth/passkeys/finish', { body: cred })),
  };
}

export type AuthApi = ReturnType<typeof createApi>;

export function createJournalApi(opts: ApiOptions = {}) {
  const c = createClient<paths>({
    baseUrl: opts.baseUrl ?? '',
    fetch: opts.fetch,
    credentials: 'same-origin',
  });
  return {
    day: (day: string) => unwrap(c.GET('/api/journal/days/{day}', { params: { path: { day } } })),
    saveEntry: (day: string, text: string) =>
      unwrap(c.PUT('/api/journal/days/{day}/entry', { params: { path: { day } }, body: { text } })),
    saveMood: (day: string, body: Schemas['JournalMoodInput']) =>
      unwrap(c.PUT('/api/journal/days/{day}/mood', { params: { path: { day } }, body })),
    deleteMood: (day: string) =>
      unwrap(c.DELETE('/api/journal/days/{day}/mood', { params: { path: { day } }, body: empty })),
    createMoment: (day: string, body: Schemas['JournalMomentInput']) =>
      unwrap(c.POST('/api/journal/days/{day}/moments', { params: { path: { day } }, body })),
    updateMoment: (id: number, body: Schemas['JournalMomentInput']) =>
      unwrap(c.PATCH('/api/journal/moments/{id}', { params: { path: { id } }, body })),
    deleteMoment: (id: number) =>
      unwrap(c.DELETE('/api/journal/moments/{id}', { params: { path: { id } }, body: empty })),
    uploadPhoto: (photo: Blob, filename = 'photo') =>
      unwrap(c.POST('/api/journal/photos', {
        body: { photo: filename },
        bodySerializer: (body) => {
          const form = new FormData();
          form.append('photo', photo, body.photo);
          return form;
        },
      })),
    photo: (id: string) =>
      unwrap(c.GET('/api/journal/photos/{id}', { params: { path: { id } }, parseAs: 'blob' })),
    days: (from: string, to: string) => unwrap(c.GET('/api/journal/days', { params: { query: { from, to } } })),
    search: (q: string) => unwrap(c.GET('/api/journal/search', { params: { query: { q } } })),
    exportZip: () => unwrap(c.GET('/api/journal/export.zip', { parseAs: 'blob' })),
  };
}

export type JournalApi = ReturnType<typeof createJournalApi>;
