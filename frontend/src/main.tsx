import '@fontsource-variable/anybody/standard.css';
import '@fontsource-variable/schibsted-grotesk';
import './theme.css';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { App } from './App.tsx';
import { NoticeProvider } from './ui/notice.tsx';

// Most answers come from Spotify, which allows the server only so many requests per day.
const queries = { retry: false, staleTime: 10 * 60_000, refetchOnWindowFocus: false };
const queryClient = new QueryClient({ defaultOptions: { queries } });

createRoot(document.getElementById('root') as HTMLElement).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <NoticeProvider>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </NoticeProvider>
    </QueryClientProvider>
  </StrictMode>,
);
