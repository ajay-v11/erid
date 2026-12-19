import type { RouteObject } from 'react-router';
import { Home } from './Home';

export const homeRoutes: RouteObject[] = [
  { path: '/', element: <Home /> },
  { path: '/task/:id', element: <Home /> },
];
