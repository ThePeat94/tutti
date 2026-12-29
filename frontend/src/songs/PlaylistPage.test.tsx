import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import { expect, test, vi } from 'vitest';
import { ApiError, api } from '../api.ts';
import { renderInRoom, song } from '../room/fixtures.tsx';
import { PlaylistPage } from './PlaylistPage.tsx';

class AlwaysVisible {
  constructor(private report: (entries: { isIntersecting: boolean }[]) => void) {}
  observe() {
    this.report([{ isIntersecting: true }]);
  }
  disconnect() {}
}

const show = (actions = {}) => {
  vi.spyOn(api, 'playlists').mockResolvedValue([{ id: 'friday', name: 'Friday', imageUrl: '', tracks: 2 }]);
  renderInRoom(
    <Routes>
      <Route path="*" element={<PlaylistPage />} />
    </Routes>,
    {},
    actions,
  );
};

const press = async (name: string) => userEvent.click(await screen.findByRole('button', { name }));

test('plays a playlist, from its beginning or from any song', async () => {
  vi.spyOn(api, 'playlistPage')
    .mockResolvedValueOnce({ tracks: [song('Copper Sky')], total: 2, next: 50 })
    .mockResolvedValueOnce({ tracks: [song('Encore')], total: 2, next: 0 });
  vi.stubGlobal('IntersectionObserver', AlwaysVisible);
  const playPlaylist = vi.fn().mockResolvedValue(undefined);
  show({ playPlaylist });
  await press('Play Playlist');
  await press('Play Encore by Somebody');
  await press('Play playlists in a random order');
  await press('Play Playlist');
  await press('Play playlists in a random order');
  expect(playPlaylist.mock.calls.map(([, order]) => order)).toEqual([
    { shuffle: false },
    { shuffle: false, startId: 'Encore', offset: 50 },
    { shuffle: true },
  ]);
  vi.unstubAllGlobals();
});

test('the last playlist that someone chooses plays', async () => {
  vi.spyOn(api, 'playlistPage').mockResolvedValue({ tracks: [song('Encore')], total: 1, next: 0 });
  const signals: AbortSignal[] = [];
  const playPlaylist = vi.fn((_id, _order, signal) => {
    signals.push(signal);
    return new Promise<void>((_, fail) => signal.addEventListener('abort', () => fail(new Error('Aborted'))));
  });
  show({ playPlaylist });
  await press('Play Playlist');
  await press('Play Encore by Somebody');
  expect(signals.map(({ aborted }) => aborted)).toEqual([true, false]);
  expect(screen.getByRole('status').textContent).toBe('');
  expect(screen.getAllByRole('button', { busy: true })).toHaveLength(1);
});

test('adds a whole playlist', async () => {
  vi.spyOn(api, 'playlistPage').mockResolvedValue({
    tracks: [song('Copper Sky'), song('Copper Sky')],
    total: 2,
    next: 0,
  });
  const addPlaylist = vi.fn().mockResolvedValue({ added: 1 });
  show({ addPlaylist });
  await press('Add to queue');
  expect(addPlaylist).toHaveBeenCalledWith('', false);
  expect((await screen.findByRole('status')).textContent).toBe('Added 1 of 2 songs from Playlist');
  expect(screen.getAllByRole('listitem')).toHaveLength(2);
});

test('goes on with a playlist after a page has failed', async () => {
  vi.stubGlobal('IntersectionObserver', AlwaysVisible);
  vi.spyOn(api, 'playlistPage')
    .mockResolvedValueOnce({ tracks: [song('Copper Sky')], total: 2, next: 1 })
    .mockRejectedValueOnce(new Error('No connection'))
    .mockResolvedValueOnce({ tracks: [song('Encore')], total: 2, next: 0 });
  show();
  await userEvent.click(await screen.findByRole('button', { name: 'Load the other songs' }));
  expect(await screen.findByText('Encore')).toBeTruthy();
  expect(screen.getAllByRole('listitem')).toHaveLength(2);
  expect(screen.queryByText('No connection')).toBeNull();
  vi.unstubAllGlobals();
});

test('explains playlists that Spotify keeps closed', async () => {
  vi.spyOn(api, 'playlistPage').mockRejectedValue(
    new ApiError(404, 'playlist_unavailable', 'Spotify keeps this playlist closed.'),
  );
  show();
  expect(await screen.findByText('Spotify keeps this playlist closed.')).toBeTruthy();
  expect(screen.queryByRole('button')).toBeNull();
});
