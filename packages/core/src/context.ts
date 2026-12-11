import { createContext, createElement, useContext, type ReactNode } from 'react';
import type { AuthApi } from './api/client';
import type { Platform } from './ports';

export interface Core {
  api: AuthApi;
  platform: Platform;
}

const CoreContext = createContext<Core | null>(null);

/** Gives hooks the API client and the platform adapters. */
export function CoreProvider(props: { core: Core; children?: ReactNode }) {
  return createElement(CoreContext.Provider, { value: props.core }, props.children);
}

export function useCore(): Core {
  const c = useContext(CoreContext);
  if (!c) throw new Error('useCore: wrap the app in <CoreProvider>');
  return c;
}

export function nowOf(core: Core): number {
  return core.platform.now ? core.platform.now() : Date.now();
}
