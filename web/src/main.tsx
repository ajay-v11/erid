import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router/dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { CoreProvider, createApi, isApiError } from '@erid/core';
import { browserPlatform } from './platform';
import { installTheme } from './theme';
import { router } from './routes';
import './styles.css';
import './screens/journal/journal.css';

installTheme();

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // API errors are answers, not blips: don't retry them.
      retry: (n, err) => !isApiError(err) && n < 3,
      staleTime: 2_000,
    },
  },
});

const core = { api: createApi(), platform: browserPlatform() };

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <CoreProvider core={core}>
        <RouterProvider router={router} />
      </CoreProvider>
    </QueryClientProvider>
  </StrictMode>,
);
