import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import { expect, test, vi } from 'vitest';
import { ApiError, api } from '../api.ts';
import { renderInRoom, song } from '../room/fixtures.tsx';
import { PlaylistPage } from './PlaylistPage.tsx';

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

test('adds a whole playlist in a random order', async () => {
  vi.spyOn(api, 'playlistPage').mockResolvedValue({
    tracks: [song('Copper Sky'), song('Copper Sky')],
    total: 2,
    next: 0,
  });
  const addPlaylist = vi.fn().mockResolvedValue({ added: 1 });
  show({ addPlaylist });
  await userEvent.click(await screen.findByRole('button', { name: 'Shuffle and add' }));
  expect(addPlaylist).toHaveBeenCalledWith('', true);
  expect((await screen.findByRole('status')).textContent).toBe('Added 1 of 2 songs from Playlist');
  expect(screen.getAllByRole('listitem')).toHaveLength(2);
});

test('goes on with a playlist after a page has failed', async () => {
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(private report: (entries: { isIntersecting: boolean }[]) => void) {}
      observe() {
        this.report([{ isIntersecting: true }]);
      }
      disconnect() {}
    },
  );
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
