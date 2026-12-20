import { Link, Outlet, useLocation } from 'react-router';
import { Book, Mark, PlansIcon, RockyIcon, SettingsIcon, TodayIcon } from '../ui/icons';

type Section = 'today' | 'plans' | 'rocky' | 'memories' | 'settings';

function sectionFor(path: string): Section | undefined {
  if (path === '/' || path === '/journal' || path.startsWith('/day/') || path.startsWith('/task/')) return 'today';
  if (path === '/plans' || path.startsWith('/plans/') || path.startsWith('/welcome/')) return 'plans';
  if (path === '/rocky' || path.startsWith('/rocky/')) return 'rocky';
  if (path.startsWith('/days') || path.startsWith('/search')) return 'memories';
  if (path.startsWith('/settings')) return 'settings';
  return undefined;
}

/**
 * The signed-in frame. At desktop width (≥1024px) the side rail from the
 * DesktopHome board replaces the phone's bottom nav; CSS hides one or the other.
 */
export function AppShell() {
  const current = sectionFor(useLocation().pathname);
  const here = (s: Section) => (current === s ? 'page' : undefined);
  return (
    <div className="app-shell">
      <nav className="side-nav" aria-label="Main">
        <span className="side-nav-mark" aria-hidden="true"><Mark size={22} /></span>
        <Link to="/" aria-current={here('today')}><TodayIcon />Today</Link>
        <Link to="/plans" aria-current={here('plans')}><PlansIcon />Plans</Link>
        <Link to="/rocky" aria-current={here('rocky')}><RockyIcon />Rocky</Link>
        <Link to="/days" aria-current={here('memories')}><Book />Memories</Link>
        <Link to="/settings/devices" className="side-nav-end" aria-current={here('settings')}><SettingsIcon />Settings</Link>
      </nav>
      <div className="app-content">
        <Outlet />
      </div>
    </div>
  );
}
