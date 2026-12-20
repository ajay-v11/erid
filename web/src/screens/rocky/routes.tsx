import type { RouteObject } from 'react-router';
import { ChatListScreen, ChatScreen, RockyTab } from './Chat';

export const rockyRoutes: RouteObject[] = [
  { path: '/rocky', element: <RockyTab /> },
  { path: '/rocky/chats', element: <ChatListScreen /> },
  { path: '/rocky/:id', element: <ChatScreen /> },
];
