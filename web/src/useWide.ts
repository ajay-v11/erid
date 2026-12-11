import { useSyncExternalStore } from 'react';
import { size } from '@erid/core';

const query = `(min-width: ${size.desktopMin}px)`;

/** True on screens wide enough for the desktop sign-in layout. */
export function useWide(): boolean {
  return useSyncExternalStore(
    (cb) => {
      const m = window.matchMedia(query);
      m.addEventListener('change', cb);
      return () => m.removeEventListener('change', cb);
    },
    () => window.matchMedia(query).matches,
  );
}
