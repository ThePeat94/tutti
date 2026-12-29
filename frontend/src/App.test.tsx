import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { App } from './App.tsx';
import { api } from './api.ts';
import { room } from './room/fixtures.tsx';
import { NoticeProvider } from './ui/notice.tsx';

/** A connection to the server that the tests control. */
class Events {
  static readonly CLOSED = 2;
  static all: Events[] = [];
  readyState = 1;
  onmessage?: (event: { data: string }) => void;
  onerror?: () => void;
  constructor() {
    Events.all.push(this);
  }
  addEventListener() {}
  close() {}
}

beforeEach(() => {
  Events.all = [];
  vi.useFakeTimers();
  vi.stubGlobal('EventSource', Events);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const passes = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

function open() {
  const { code } = room();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <NoticeProvider>
        <MemoryRouter initialEntries={[`/r/${code}`]}>
          <App />
        </MemoryRouter>
      </NoticeProvider>
    </QueryClientProvider>,
  );
}

test('the room stays on the screen while the server restarts', async () => {
  const me = vi
    .spyOn(api, 'me')
    .mockResolvedValue({ id: 'Ada', name: 'Ada', imageUrl: '', room: room().code });
  open();
  await passes(0);
  const [first] = Events.all;
  act(() => first?.onmessage?.({ data: JSON.stringify(room()) }));
  expect(screen.getByRole('heading', { name: 'Copper Sky' })).toBeTruthy();

  me.mockRejectedValue(new Error('No answer'));
  Object.assign(first ?? {}, { readyState: Events.CLOSED });
  act(() => first?.onerror?.());
  await passes(20_000);
  expect(screen.getByRole('heading', { name: 'Copper Sky' })).toBeTruthy();
  expect(Events.all.length).toBeGreaterThan(1);
});

test('says when the server does not answer at all', async () => {
  vi.spyOn(api, 'me').mockRejectedValue(new Error('No answer'));
  open();
  await passes(10_000);
  expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
});
