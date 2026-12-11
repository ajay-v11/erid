// React hooks for the auth screens (TanStack Query). Screens call these and
// render what they return; they hold no auth logic of their own.

import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import { isApiError, type DeviceState } from '../api/client';
import { nowOf, useCore } from '../context';
import { WebAuthnCancelled, WebAuthnExists } from '../ports';
import { deviceRows, methodRows, setupDoneWays, thisDeviceLine } from './devices';
import { secondsUntil } from './format';
import { canSubmitPassword, viewAfterError, viewAt, type PasswordView } from './password';
import {
  restoreSetup,
  serializeSetup,
  setupErrorFrom,
  setupReducer,
  type SetupState,
} from './setup';
import { shouldRequestCode, stageFrom, type Stage } from './stage';

export const authKeys = {
  device: ['auth', 'device'] as const,
  devices: ['auth', 'devices'] as const,
  methods: ['auth', 'methods'] as const,
};

const PAIRED_AT = 'erid.device.pairedAt';
const SETUP = 'erid.setup';

/** A clock that ticks every `ms` while `on`. */
export function useNow(ms = 1000, on = true): number {
  const core = useCore();
  const [now, setNow] = useState(() => nowOf(core));
  useEffect(() => {
    if (!on) return;
    setNow(nowOf(core));
    const id = setInterval(() => setNow(nowOf(core)), ms);
    return () => clearInterval(id);
  }, [ms, on, core]);
  return now;
}

// ---- this device ----

/** GET /api/auth/device. `null` means the server doesn't know this device. */
export function useDevice(opts: { poll?: number } = {}) {
  const { api } = useCore();
  return useQuery({
    queryKey: authKeys.device,
    queryFn: async (): Promise<DeviceState | null> => {
      try {
        return await api.getDevice();
      } catch (e) {
        if (isApiError(e, 'no_device')) return null;
        throw e;
      }
    },
    refetchInterval: opts.poll,
    refetchOnWindowFocus: true,
  });
}

export function useStage(): Stage & { error?: unknown } {
  const q = useDevice();
  const stage = stageFrom(q.data);
  return q.isError && q.data === undefined ? { ...stage, error: q.error } : stage;
}

function markSignedIn(qc: QueryClient, signedIn: boolean) {
  qc.setQueryData<DeviceState | null>(authKeys.device, (old) =>
    old ? { ...old, signedIn, setupNeeded: signedIn ? false : old.setupNeeded } : old,
  );
  if (!signedIn) {
    qc.removeQueries({ queryKey: authKeys.devices });
    qc.removeQueries({ queryKey: authKeys.methods });
  }
  void qc.invalidateQueries({ queryKey: authKeys.device });
}

/** Errors that mean "this device's standing changed": re-read it. */
function recheckOn(qc: QueryClient, e: unknown) {
  if (
    isApiError(e, 'no_device') ||
    isApiError(e, 'not_paired') ||
    isApiError(e, 'setup_needed') ||
    isApiError(e, 'already_set_up') ||
    isApiError(e, 'unauthorized')
  ) {
    void qc.invalidateQueries({ queryKey: authKeys.device });
  }
}

// ---- pairing (NewDevice) ----

export type PairingProblem = 'too_many_pending' | 'rate_limited' | 'failed';

export function usePairing() {
  const core = useCore();
  const qc = useQueryClient();
  const device = useDevice({ poll: 3000 });
  const state = device.data;
  const [problem, setProblem] = useState<{ kind: PairingProblem; retryAt: number } | null>(null);
  const inFlight = useRef(false);
  const now = useNow(1000);

  const request = useCallback(async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    try {
      const st = await core.api.createDevice();
      setProblem(null);
      qc.setQueryData(authKeys.device, st);
    } catch (e) {
      const t = nowOf(core);
      if (isApiError(e, 'rate_limited')) setProblem({ kind: 'rate_limited', retryAt: t + (e.retryAfterSeconds ?? 600) * 1000 });
      else if (isApiError(e, 'too_many_pending')) setProblem({ kind: 'too_many_pending', retryAt: t + 60_000 });
      else setProblem({ kind: 'failed', retryAt: t + 15_000 });
    } finally {
      inFlight.current = false;
    }
  }, [core, qc]);

  // Ask for a code only when there is no device or its code ran out.
  const blocked = problem !== null && problem.retryAt > now;
  useEffect(() => {
    if (device.isSuccess && !device.isFetching && shouldRequestCode(state) && !blocked) void request();
  }, [device.isSuccess, device.isFetching, state, blocked, request]);

  const expiresAt = state?.pairing ? Date.parse(state.pairing.expiresAt) : null;
  const secondsLeft = expiresAt ? secondsUntil(expiresAt, now) : 0;

  // The code just ran out: re-read the state (which says `expired`, so we POST).
  useEffect(() => {
    if (expiresAt && secondsLeft === 0) void qc.invalidateQueries({ queryKey: authKeys.device });
  }, [expiresAt, secondsLeft, qc]);

  // Remember when this device was added, for "This phone · added 9 Dec".
  const paired = state?.status === 'paired';
  useEffect(() => {
    if (paired && !core.platform.storage.get(PAIRED_AT)) core.platform.storage.set(PAIRED_AT, String(nowOf(core)));
    if (state === null) core.platform.storage.remove(PAIRED_AT);
  }, [paired, state, core]);

  return {
    code: state?.status === 'pending' ? (state.pairing?.code ?? null) : null,
    secondsLeft,
    paired,
    problem: blocked ? problem!.kind : null,
  };
}

// ---- passkeys ----

type PasskeyPhase = 'idle' | 'waiting' | 'failed' | 'exists';

function usePasskeyCeremony(run: () => Promise<void>) {
  const { platform } = useCore();
  const qc = useQueryClient();
  const [phase, setPhase] = useState<PasskeyPhase>('idle');
  const start = useCallback(async () => {
    setPhase('waiting');
    try {
      await run();
      setPhase('idle');
    } catch (e) {
      if (e instanceof WebAuthnCancelled) setPhase('idle');
      else if (e instanceof WebAuthnExists) setPhase('exists');
      else {
        recheckOn(qc, e);
        setPhase('failed');
      }
    }
  }, [run, qc]);
  const cancel = useCallback(() => {
    platform.webauthn.cancel();
    setPhase('idle');
  }, [platform]);
  return { phase, waiting: phase === 'waiting', failed: phase === 'failed', exists: phase === 'exists', start, cancel };
}

/** Sign in with a passkey. On success the device turns signed in. */
export function usePasskeySignIn() {
  const { api, platform } = useCore();
  const qc = useQueryClient();
  const run = useCallback(async () => {
    const opts = await api.passkeyBegin();
    const cred = await platform.webauthn.get(opts.publicKey);
    await api.passkeyFinish(cred);
    markSignedIn(qc, true);
  }, [api, platform, qc]);
  return usePasskeyCeremony(run);
}

/** Add another passkey while signed in (Settings › Ways in › Passkeys). */
export function useAddPasskey() {
  const { api, platform } = useCore();
  const qc = useQueryClient();
  const run = useCallback(async () => {
    const opts = await api.addPasskeyBegin();
    const cred = await platform.webauthn.create(opts.publicKey);
    const methods = await api.addPasskeyFinish(cred);
    qc.setQueryData(authKeys.methods, methods);
  }, [api, platform, qc]);
  return usePasskeyCeremony(run);
}

// ---- password + code ----

export function usePasswordSignIn() {
  const core = useCore();
  const qc = useQueryClient();
  const stage = useStage();
  const serverPause = stage.kind === 'signedOut' ? stage.pausedUntil : undefined;
  const [view, setView] = useState<PasswordView>({ kind: 'open' });
  const ticking = view.kind === 'paused' || (serverPause !== undefined && serverPause > nowOf(core));
  const now = useNow(1000, ticking);
  const shown = viewAt(view, ticking ? now : nowOf(core), serverPause);

  const m = useMutation({
    mutationFn: (v: { password: string; code: string }) => core.api.password(v.password, v.code),
    onSuccess: () => markSignedIn(qc, true),
    onError: (e) => {
      recheckOn(qc, e);
      setView(viewAfterError(e, nowOf(core)));
    },
  });

  return {
    view: shown,
    secondsLeft: shown.kind === 'paused' ? secondsUntil(shown.until, now) : 0,
    submitting: m.isPending,
    canSubmit: canSubmitPassword,
    submit: (password: string, code: string) => {
      if (m.isPending || shown.kind === 'paused' || !canSubmitPassword(password, code)) return;
      m.mutate({ password, code });
    },
  };
}

// ---- first-time setup ----

export function useSetupFlow() {
  const core = useCore();
  const { api, platform } = core;
  const qc = useQueryClient();
  const [state, dispatch] = useReducer(setupReducer, undefined, (): SetupState =>
    restoreSetup(platform.session.get(SETUP), nowOf(core)),
  );
  const [pending, setPending] = useState(false);
  const [waitingPasskey, setWaitingPasskey] = useState(false);
  const now = useNow(1000, state.step !== 'code' && state.step !== 'done');

  useEffect(() => {
    dispatch({ type: 'tick', now });
  }, [now]);

  useEffect(() => {
    if (state.step === 'done' || state.step === 'code') platform.session.remove(SETUP);
    else platform.session.set(SETUP, serializeSetup(state));
  }, [state, platform]);

  const run = useCallback(
    async (fn: () => Promise<void>) => {
      setPending(true);
      dispatch({ type: 'clearError' });
      try {
        await fn();
      } catch (e) {
        recheckOn(qc, e);
        if (!(e instanceof WebAuthnCancelled)) dispatch({ type: 'failed', error: setupErrorFrom(e, state.step) });
      } finally {
        setPending(false);
      }
    },
    [qc, state.step],
  );

  // The authenticator step needs a secret; ask for one when we arrive.
  const asked = useRef(false);
  useEffect(() => {
    if (state.step !== 'authenticator') {
      asked.current = false;
      return;
    }
    if (state.totp || asked.current) return;
    asked.current = true;
    void run(async () => {
      const t = await api.setupTotp();
      dispatch({ type: 'totpIssued', uri: t.uri, secret: t.secret });
    });
  }, [state.step, state.totp, api, run]);

  return {
    state,
    pending,
    waitingPasskey,
    redeem: (code: string) =>
      run(async () => {
        const s = await api.setupRedeem(code);
        dispatch({ type: 'redeemed', expiresAt: Date.parse(s.expiresAt) });
      }),
    createPasskey: async () => {
      setWaitingPasskey(true);
      try {
        await run(async () => {
          const opts = await api.setupPasskeyBegin();
          const cred = await platform.webauthn.create(opts.publicKey);
          await api.setupPasskeyFinish(cred);
          dispatch({ type: 'passkeyCreated' });
        });
      } finally {
        setWaitingPasskey(false);
      }
    },
    cancelPasskey: () => {
      platform.webauthn.cancel();
      setWaitingPasskey(false);
    },
    skipPasskey: () => dispatch({ type: 'passkeySkipped' }),
    setPassword: (password: string) =>
      run(async () => {
        await api.setupPassword(password);
        dispatch({ type: 'passwordSet' });
      }),
    confirm: (code: string) =>
      run(async () => {
        await api.setupConfirm(code);
        dispatch({ type: 'confirmed' });
        markSignedIn(qc, true);
      }),
    back: () => dispatch({ type: 'back' }),
    clearError: () => dispatch({ type: 'clearError' }),
    ways: setupDoneWays(state.passkey, platform.userAgent),
  };
}

// ---- signed in: devices and ways in ----

function useSignedInQuery<T>(key: readonly unknown[], fn: () => Promise<T>) {
  const qc = useQueryClient();
  return useQuery({
    queryKey: key,
    queryFn: async () => {
      try {
        return await fn();
      } catch (e) {
        recheckOn(qc, e);
        throw e;
      }
    },
  });
}

export function useDevicesAndMethods() {
  const core = useCore();
  const devices = useSignedInQuery(authKeys.devices, core.api.devices);
  const methods = useSignedInQuery(authKeys.methods, core.api.methods);
  const now = useNow(60_000);

  // Remember this device's pairing date for the sign-in screen.
  const current = devices.data?.devices.find((d) => d.current);
  useEffect(() => {
    if (current?.pairedAt) core.platform.storage.set(PAIRED_AT, String(Date.parse(current.pairedAt)));
  }, [current?.pairedAt, core]);

  const list = devices.data?.devices;
  return {
    loading: devices.isPending || methods.isPending,
    error: devices.error ?? methods.error,
    devices: useMemo(() => (list ? deviceRows(list, now) : []), [list, now]),
    methods: useMemo(
      () => (methods.data && list ? methodRows(methods.data, list) : []),
      [methods.data, list],
    ),
  };
}

export function useSignOutDevice() {
  const { api } = useCore();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => api.signOutDevice(id),
    onSettled: () => qc.invalidateQueries({ queryKey: authKeys.devices }),
    onError: (e) => recheckOn(qc, e),
  });
}

export function useSignOut() {
  const { api } = useCore();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.signOut(),
    onSuccess: () => markSignedIn(qc, false),
    onError: (e) => recheckOn(qc, e),
  });
}

export function useSignOutEverywhere() {
  const { api } = useCore();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.signOutEverywhere(),
    onSuccess: () => markSignedIn(qc, false),
    onError: (e) => recheckOn(qc, e),
  });
}

/** "This phone · added 9 Dec" (the date once known). */
export function useThisDeviceLine(): string {
  const { platform } = useCore();
  const raw = platform.storage.get(PAIRED_AT);
  const ms = raw ? Number(raw) : null;
  return thisDeviceLine(platform.userAgent, ms && Number.isFinite(ms) ? ms : null);
}
