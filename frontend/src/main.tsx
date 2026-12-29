import '@fontsource-variable/anybody/standard.css';
import '@fontsource-variable/schibsted-grotesk';
import './theme.css';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { App } from './App.tsx';
import { NoticeProvider } from './ui/notice.tsx';

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 } } });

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
