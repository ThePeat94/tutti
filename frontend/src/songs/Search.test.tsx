import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, test, vi } from 'vitest';
import { ApiError, api } from '../api.ts';
import { renderInRoom, song } from '../room/fixtures.tsx';
import { Search } from './Search.tsx';

beforeEach(() => {
  vi.spyOn(api, 'playlistPage').mockResolvedValue({ tracks: [song('Encore')], total: 1, next: 0 });
});

async function searchFor(text: string, titles: string[], change = {}, actions = {}) {
  const search = vi.spyOn(api, 'search').mockResolvedValue(titles.map((title) => song(title)));
  renderInRoom(<Search />, change, actions);
  await userEvent.clear(screen.getByRole('searchbox'));
  await userEvent.type(screen.getByRole('searchbox'), text);
  return search;
}

/** Moves a finger over the row of a song. */
function swipe(title: string, x: number, y = 0) {
  const row = screen.getByText(title);
  const at = (clientX: number, clientY: number) => ({
    pointerId: 1,
    pointerType: 'touch',
    isPrimary: true,
    clientX,
    clientY,
  });
  fireEvent.pointerDown(row, at(100, 100));
  fireEvent.pointerMove(row, at(100 + x / 2, 100 + y / 2));
  fireEvent.pointerMove(row, at(100 + x, 100 + y));
  fireEvent.pointerUp(row, at(100 + x, 100 + y));
}

test('searches once after typing and adds a song', async () => {
  const addTrack = vi.fn().mockResolvedValue({ added: 1 });
  const search = await searchFor('copper', ['Copper Sky'], {}, { addTrack });
  await userEvent.click(await screen.findByRole('button', { name: 'Add Copper Sky' }));
  expect(search.mock.calls).toEqual([['copper']]);
  expect(addTrack).toHaveBeenCalledWith('Copper Sky');
  expect((await screen.findByRole('status')).textContent).toBe('Added to your queue');
});

test('a touch plays a song', async () => {
  const playTrack = vi.fn().mockResolvedValue(undefined);
  await searchFor('copper', ['Copper Sky'], {}, { playTrack });
  await userEvent.click(await screen.findByText('Copper Sky'));
  expect(playTrack).toHaveBeenCalledWith('Copper Sky', expect.anything());
});

test('a swipe to the right adds a song', async () => {
  const addTrack = vi.fn().mockResolvedValue({ added: 1 });
  const playTrack = vi.fn();
  await searchFor('copper', ['Copper Sky'], {}, { addTrack, playTrack });
  await screen.findByText('Copper Sky');
  swipe('Copper Sky', 40);
  swipe('Copper Sky', -200);
  swipe('Copper Sky', 90, 200);
  expect(addTrack).not.toHaveBeenCalled();
  swipe('Copper Sky', 120);
  await waitFor(() => expect(addTrack).toHaveBeenCalledOnce());
  fireEvent.click(screen.getByText('Copper Sky')); // some browsers send it after a swipe
  expect(playTrack).not.toHaveBeenCalled();
});

test('a song in the own queue can be taken out again', async () => {
  const remove = vi.fn().mockResolvedValue(undefined);
  const queue = [song('Encore'), song('Harbour Lights', { addedBy: 'Ben' }), song('Copper Sky')];
  await searchFor('sky', ['Copper Sky', 'Harbour Lights'], { queue }, { remove });
  await userEvent.click(await screen.findByRole('button', { name: 'Take Copper Sky out of your queue' }));
  expect(remove).toHaveBeenCalledWith('item-Copper Sky');
  expect(screen.getByRole('button', { name: 'Add Harbour Lights' })).toBeTruthy();
});

test('shows why a song could not be added', async () => {
  const addTrack = vi.fn().mockRejectedValue(new ApiError(409, 'queue_full', 'The queue is full.'));
  await searchFor('copper', ['Copper Sky'], {}, { addTrack });
  await userEvent.click(await screen.findByRole('button', { name: 'Add Copper Sky' }));
  await waitFor(() => expect(screen.getByRole('status').textContent).toBe('The queue is full.'));
  expect(screen.getByRole('button', { name: 'Add Copper Sky' })).toBeTruthy();
});

test('suggests what to do without a result', async () => {
  await searchFor('zzz', []);
  expect(await screen.findByText(/No song found/)).toBeTruthy();
});

test('suggests liked songs before the first search', async () => {
  renderInRoom(<Search />);
  await userEvent.clear(screen.getByRole('searchbox'));
  expect(await screen.findByRole('button', { name: 'Add Encore' })).toBeTruthy();
});
