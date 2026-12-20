import type { RouteObject } from 'react-router';

// The card and sheet gallery with fixture data, for development and visual
// checks only. It is not in production builds.
export const devRoutes: RouteObject[] = import.meta.env.DEV
  ? [{ path: '/dev/rocky', lazy: async () => ({ Component: (await import('./DevRocky')).DevRocky }) }]
  : [];
