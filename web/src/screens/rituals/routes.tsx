import type { RouteObject } from 'react-router';
import { EveningPlan, EveningReview } from './Evening';
import { MonthReview, MonthSet } from './Month';
import { PhaseChange, PhaseCreate, PhaseEnd } from './Phase';
import { WeekCheckin, WeekPlan, WeekReview } from './Week';
import './rituals.css';

/** Signed-in routes for the rituals screens. Owned by the rituals builder; routes.tsx only spreads this list. */
export const ritualsRoutes: RouteObject[] = [
  { path: '/rituals/evening', element: <EveningReview /> },
  { path: '/rituals/evening/plan', element: <EveningPlan /> },
  { path: '/rituals/week-checkin', element: <WeekCheckin /> },
  { path: '/rituals/week-review/:week', element: <WeekReview /> },
  { path: '/rituals/week-plan/:week', element: <WeekPlan /> },
  { path: '/rituals/month-review/:month', element: <MonthReview /> },
  { path: '/rituals/month-set/:month', element: <MonthSet /> },
  { path: '/rituals/phase/new', element: <PhaseCreate /> },
  { path: '/rituals/phase/:id/change', element: <PhaseChange /> },
  { path: '/rituals/phase/:id/end', element: <PhaseEnd /> },
];
