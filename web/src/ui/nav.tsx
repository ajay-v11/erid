// The phone's bottom nav, from the Home and Journal boards. Desktop uses the
// shell's side rail.

import { Link } from 'react-router';
import { Book, PlansIcon, RockyIcon, TodayIcon } from './icons';

export type MainTab = 'today' | 'plans' | 'rocky' | 'memories';

export function MainNav({ current }: { current: MainTab }) {
  const here = (tab: MainTab) => (current === tab ? 'page' : undefined);
  return (
    <nav className="j-nav" aria-label="Main">
      <Link to="/" aria-current={here('today')}><TodayIcon />Today</Link>
      <Link to="/plans" aria-current={here('plans')}><PlansIcon />Plans</Link>
      <Link to="/rocky" aria-current={here('rocky')}><RockyIcon />Rocky</Link>
      <Link to="/days" aria-current={here('memories')}><Book />Memories</Link>
    </nav>
  );
}
