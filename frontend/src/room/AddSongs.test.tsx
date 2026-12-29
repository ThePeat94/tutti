import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import { ApiError, api, roomApi } from '../api.ts';
import { NoticeProvider } from '../ui/notice.tsx';
import { AddSongs } from './AddSongs.tsx';
import { song } from './fixtures.ts';

function show(addTrack = vi.fn().mockResolvedValue({ added: 1 })) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <NoticeProvider>
        <AddSongs actions={{ ...roomApi('ABC'), addTrack }} />
      </NoticeProvider>
    </QueryClientProvider>,
  );
  return addTrack;
}

test('searches once after typing and adds a song', async () => {
  const search = vi.spyOn(api, 'search').mockResolvedValue([song('Copper Sky')]);
  const addTrack = show();
  await userEvent.type(screen.getByRole('searchbox'), 'copper');
  await userEvent.click(await screen.findByRole('button', { name: 'Add Copper Sky' }));
  expect(search.mock.calls).toEqual([['copper']]);
  expect(addTrack).toHaveBeenCalledWith('Copper Sky');
  expect(await screen.findByRole('button', { name: 'Added Copper Sky' })).toBeTruthy();
});

test('shows why a song could not be added', async () => {
  vi.spyOn(api, 'search').mockResolvedValue([song('Copper Sky')]);
  show(vi.fn().mockRejectedValue(new ApiError(409, 'queue_full', 'The queue is full.')));
  await userEvent.type(screen.getByRole('searchbox'), 'copper');
  await userEvent.click(await screen.findByRole('button', { name: 'Add Copper Sky' }));
  expect((await screen.findByRole('status')).textContent).toBe('The queue is full.');
  expect(screen.getByRole('button', { name: 'Add Copper Sky' })).toBeTruthy();
});

test('suggests what to do without a result', async () => {
  vi.spyOn(api, 'search').mockResolvedValue([]);
  show();
  await userEvent.type(screen.getByRole('searchbox'), 'zzz');
  expect(await screen.findByText(/No song found/)).toBeTruthy();
});
