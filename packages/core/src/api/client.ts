import createClient from 'openapi-fetch';
import type { components, paths } from './schema';
import { readRockyEvents } from '../rocky/stream';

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
  /** With `stale` from a Rocky apply or undo: the proposal as it is now. */
  readonly proposal?: Schemas['RockyProposal'];

  constructor(status: number, body: Partial<Schemas['Error']> | undefined) {
    super(body?.message ?? `HTTP ${status}`);
    this.name = 'ApiError';
    this.status = status;
    this.code = body?.error ?? 'internal';
    this.triesLeft = body?.triesLeft;
    this.retryAfterSeconds = body?.retryAfterSeconds;
    this.proposal = body?.proposal;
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
    plans: createPlansApi(opts),
    rocky: {
      status: () => unwrap(c.GET('/api/rocky/status')),
      models: () => unwrap(c.GET('/api/rocky/models')),
      persona: () => unwrap(c.GET('/api/rocky/persona')),
      savePersona: (body: Schemas['RockyPersona']) => unwrap(c.PUT('/api/rocky/persona', { body })),
      chats: () => unwrap(c.GET('/api/rocky/chats')),
      create: (mode?: Schemas['RockyMode']) => unwrap(c.POST('/api/rocky/chats', { body: mode ? { mode } : {} })),
      chat: (id: number) => unwrap(c.GET('/api/rocky/chats/{id}', { params: { path: { id } } })),
      setMode: (id: number, mode: Schemas['RockyMode']) =>
        unwrap(c.PATCH('/api/rocky/chats/{id}', { params: { path: { id } }, body: { mode } })),
      rename: (id: number, title: string) =>
        unwrap(c.PATCH('/api/rocky/chats/{id}', { params: { path: { id } }, body: { title } })),
      /** Move a chat to the trash (a running reply stops first). */
      trash: (id: number) => unwrap(c.DELETE('/api/rocky/chats/{id}', { params: { path: { id } } })),
      restore: (id: number) =>
        unwrap(c.POST('/api/rocky/chats/{id}/restore', { params: { path: { id } }, body: empty })),
      trashed: () => unwrap(c.GET('/api/rocky/trash')),
      /** Delete a chat in the trash for good. */
      deleteForever: (id: number) => unwrap(c.DELETE('/api/rocky/trash/{id}', { params: { path: { id } } })),
      emptyTrash: () => unwrap(c.DELETE('/api/rocky/trash')),
      proposals: (id: number) => unwrap(c.GET('/api/rocky/chats/{id}/proposals', { params: { path: { id } } })),
      /** Apply a pending card, with tweaked ops if given. Stale throws ApiError `stale` carrying the proposal. */
      apply: (id: number, ops?: Schemas['RockyApplyInput']['ops']) =>
        unwrap(c.POST('/api/rocky/proposals/{id}/apply', { params: { path: { id } }, body: ops ? { ops } : {} })),
      /** Dry-run tweaked ops; nothing is saved. */
      preview: (id: number, ops: Schemas['RockyPreviewInput']['ops']) =>
        unwrap(c.POST('/api/rocky/proposals/{id}/preview', { params: { path: { id } }, body: { ops } })),
      recheck: (id: number) =>
        unwrap(c.POST('/api/rocky/proposals/{id}/recheck', { params: { path: { id } }, body: empty })),
      dismiss: (id: number) =>
        unwrap(c.POST('/api/rocky/proposals/{id}/dismiss', { params: { path: { id } }, body: empty })),
      /** Undo an applied card or a log. Stale throws ApiError `stale` carrying the proposal. */
      undo: (id: number) =>
        unwrap(c.POST('/api/rocky/proposals/{id}/undo', { params: { path: { id } }, body: empty })),
      stop: (id: number) => unwrap(c.POST('/api/rocky/chats/{id}/stop', { params: { path: { id } }, body: empty })),
      send: (id: number, text: string, signal?: AbortSignal) =>
        readRockyEvents(unwrap(c.POST('/api/rocky/chats/{id}/messages', {
          params: { path: { id } }, body: { text }, signal, parseAs: 'stream',
        }))),
      live: (id: number, after = 0, signal?: AbortSignal, epoch?: string) =>
        readRockyEvents(unwrap(c.GET('/api/rocky/chats/{id}/live', {
          params: { path: { id }, query: epoch ? { after, epoch } : { after } }, signal, parseAs: 'stream',
        }))),
    },
    models: {
      /** This month's spend and the budget. 404 when the models module is off. */
      usage: () => unwrap(c.GET('/api/models/usage')),
    },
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
    saveEntry: (day: string, text: string, base_updated_at?: number) =>
      unwrap(c.PUT('/api/journal/days/{day}/entry', { params: { path: { day } }, body: { text, base_updated_at } })),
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

export function createPlansApi(opts: ApiOptions = {}) {
  const c = createClient<paths>({
    baseUrl: opts.baseUrl ?? '',
    fetch: opts.fetch,
    credentials: 'same-origin',
  });
  return {
    today: () => unwrap(c.GET('/api/plans/today')),
    goals: () => unwrap(c.GET('/api/plans/goals')),
    goal: (id: number) => unwrap(c.GET('/api/plans/goals/{id}', { params: { path: { id } } })),
    goalActivity: (id: number, from: string, to: string) =>
      unwrap(c.GET('/api/plans/goals/{id}/activity', { params: { path: { id }, query: { from, to } } })),
    createGoal: (body: Schemas['PlansGoalInput']) => unwrap(c.POST('/api/plans/goals', { body })),
    updateGoal: (id: number, body: Schemas['PlansGoalInput']) =>
      unwrap(c.PUT('/api/plans/goals/{id}', { params: { path: { id } }, body })),
    archiveGoal: (id: number) =>
      unwrap(c.DELETE('/api/plans/goals/{id}', { params: { path: { id } }, body: empty })),
    replaceRoadmap: (id: number, body: Schemas['PlansRoadmapInput']) =>
      unwrap(c.PUT('/api/plans/goals/{id}/roadmap', { params: { path: { id } }, body })),
    setRoadmapDone: (id: number, done: boolean) =>
      unwrap(c.PUT('/api/plans/roadmap-items/{id}/done', { params: { path: { id } }, body: { done } })),
    task: (id: number) => unwrap(c.GET('/api/plans/tasks/{id}', { params: { path: { id } } })),
    createTask: (body: Schemas['PlansTaskInput']) => unwrap(c.POST('/api/plans/tasks', { body })),
    updateTask: (id: number, body: Schemas['PlansTaskInput']) =>
      unwrap(c.PUT('/api/plans/tasks/{id}', { params: { path: { id } }, body })),
    deleteTask: (id: number) =>
      unwrap(c.DELETE('/api/plans/tasks/{id}', { params: { path: { id } }, body: empty })),
    setTaskDone: (id: number, done: boolean) =>
      unwrap(c.PUT('/api/plans/tasks/{id}/done', { params: { path: { id } }, body: { done } })),
    setTaskSkipped: (id: number, skipped: boolean) =>
      unwrap(c.PUT('/api/plans/tasks/{id}/skip', { params: { path: { id } }, body: { skipped } })),
    moveTask: (id: number, day: string) =>
      unwrap(c.PUT('/api/plans/tasks/{id}/move', { params: { path: { id } }, body: { day } })),
    reorderTasks: (day: string, ids: number[]) =>
      unwrap(c.PUT('/api/plans/days/{day}/order', { params: { path: { day } }, body: { ids } })),
    day: (day: string) => unwrap(c.GET('/api/plans/days/{day}', { params: { path: { day } } })),
    week: (week: string) => unwrap(c.GET('/api/plans/weeks/{week}', { params: { path: { week } } })),
    setWeek: (week: string, body: Schemas['PlansWeekInput']) =>
      unwrap(c.PUT('/api/plans/weeks/{week}', { params: { path: { week } }, body })),
    month: (month: string) => unwrap(c.GET('/api/plans/months/{month}', { params: { path: { month } } })),
    setMonth: (month: string, body: Schemas['PlansTargetsInput']) =>
      unwrap(c.PUT('/api/plans/months/{month}', { params: { path: { month } }, body })),
    phase: (id: number) => unwrap(c.GET('/api/plans/phases/{id}', { params: { path: { id } } })),
    currentPhase: () => unwrap(c.GET('/api/plans/phases/current')),
    createPhase: (body: Schemas['PlansPhaseInput']) => unwrap(c.POST('/api/plans/phases', { body })),
    updatePhase: (id: number, body: Schemas['PlansPhaseInput']) =>
      unwrap(c.PUT('/api/plans/phases/{id}', { params: { path: { id } }, body })),
    cancelPhase: (id: number) =>
      unwrap(c.DELETE('/api/plans/phases/{id}', { params: { path: { id } }, body: empty })),
    closePhase: (id: number, body: Schemas['PlansClosePhaseInput']) =>
      unwrap(c.PUT('/api/plans/phases/{id}/close', { params: { path: { id } }, body })),
    ritual: (kind: Schemas['PlansRitualKind'], period: string) =>
      unwrap(c.GET('/api/plans/rituals/{kind}/{period}', { params: { path: { kind, period } } })),
    saveRitual: (kind: Schemas['PlansRitualKind'], period: string, body: Schemas['PlansRitualInput']) =>
      unwrap(c.POST('/api/plans/rituals/{kind}/{period}', { params: { path: { kind, period } }, body })),
    history: (from: string, to: string) =>
      unwrap(c.GET('/api/plans/history', { params: { query: { from, to } } })),
  };
}

export type PlansApi = ReturnType<typeof createPlansApi>;
