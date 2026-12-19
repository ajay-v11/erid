import type { RouteObject } from 'react-router';
import { PlansScreen } from './Plans';
import { GoalScreen } from './Goal';
import { RoadmapEditScreen } from './RoadmapEdit';
import { NewGoalScreen } from './NewGoal';
import { FirstGoalsScreen } from './FirstGoals';

/** Signed-in routes for the plans screens. Owned by the plans builder; routes.tsx only spreads this list. */
export const plansRoutes: RouteObject[] = [
  { path: '/plans', element: <PlansScreen /> },
  { path: '/plans/goals/new', element: <NewGoalScreen /> },
  { path: '/plans/goals/:id', element: <GoalScreen /> },
  { path: '/plans/goals/:id/roadmap', element: <RoadmapEditScreen /> },
  { path: '/welcome/goals', element: <FirstGoalsScreen /> },
];
