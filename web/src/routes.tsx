import type { ReactNode } from 'react';
import { Navigate, Outlet, createBrowserRouter } from 'react-router';
import { placeFor, useStage, type StageKind } from '@erid/core';
import { NewDevice } from './screens/NewDevice';
import { SignIn } from './screens/SignIn';
import { SignInPassword } from './screens/SignInPassword';
import { Setup } from './screens/Setup';
import { JournalToday } from './screens/journal/Today';
import { JournalDay } from './screens/journal/Day';
import { JournalDays, JournalSearch } from './screens/journal/Archive';
import { Devices } from './screens/Devices';
import { Brand } from './ui/parts';
import { AppShell } from './shell/AppShell';
import { homeRoutes } from './screens/home/routes';
import { plansRoutes } from './screens/plans/routes';
import { ritualsRoutes } from './screens/rituals/routes';
import { rockyRoutes } from './screens/rocky/routes';
import { devRoutes } from './screens/rocky/dev';

const paths = { pair: '/pair', setup: '/setup', signin: '/signin', home: '/' } as const;

/** Shows the route only in the allowed stages; otherwise sends to where the device belongs. */
function Gate({ allow, children }: { allow: StageKind[]; children?: ReactNode }) {
  const stage = useStage();
  if (stage.kind === 'loading') return <Waiting failed={'error' in stage && stage.error !== undefined} />;
  if (!allow.includes(stage.kind)) {
    const place = placeFor(stage);
    return <Navigate to={place ? paths[place] : '/'} replace />;
  }
  return <>{children ?? <Outlet />}</>;
}

function Waiting({ failed }: { failed: boolean }) {
  return (
    <main className="screen">
      <div className="screen-top">
        <Brand dim />
        {failed && <p className="sub">Can't reach Erid right now. Retrying…</p>}
      </div>
    </main>
  );
}

export const router = createBrowserRouter([
  { path: '/pair', element: <Gate allow={['unpaired']}><NewDevice /></Gate> },
  { path: '/setup', element: <Gate allow={['setup', 'signedIn']}><Setup /></Gate> },
  { path: '/signin', element: <Gate allow={['signedOut']}><SignIn /></Gate> },
  { path: '/signin/password', element: <Gate allow={['signedOut']}><SignInPassword /></Gate> },
  {
    element: <Gate allow={['signedIn']}><AppShell /></Gate>,
    children: [
      { path: '/journal', element: <JournalToday /> },
      { path: '/day/:date', element: <JournalDay /> },
      { path: '/days', element: <JournalDays /> },
      { path: '/search', element: <JournalSearch /> },
      { path: '/settings/devices', element: <Devices /> },
      ...homeRoutes,
      ...plansRoutes,
      ...ritualsRoutes,
      ...rockyRoutes,
    ],
  },
  ...devRoutes,
  { path: '*', element: <Navigate to="/" replace /> },
]);
