import { act, fireEvent, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import { api, type Listener } from '../api.ts';
import { listener, renderInRoom } from './fixtures.tsx';
import { MyStatus } from './MyStatus.tsx';
import type { LiveRoom } from './useRoom.ts';

function show(change: Partial<Listener>, room: Partial<LiveRoom> = {}) {
  const rejoin = vi.fn().mockResolvedValue(undefined);
  renderInRoom(<MyStatus />, { listeners: [listener('Ada', change)], ...room }, { rejoin });
  return { rejoin };
}

test('says nothing while everything works', () => {
  show({ status: 'in_sync' });
  expect(screen.queryByRole('heading')).toBeNull();
});

test('brings me back after a pause', async () => {
  const actions = show({ status: 'paused' });
  await userEvent.click(screen.getByRole('button', { name: 'Rejoin' }));
  expect(actions.rejoin).toHaveBeenCalledWith();
});

test('leaves it to the play button when the whole room is paused', () => {
  show({ status: 'paused' }, { playing: false });
  expect(screen.getByRole('heading').textContent).toBe('You paused the music');
  expect(screen.queryByRole('button')).toBeNull();
});

test('uses my app again after a long silence', async () => {
  const actions = show({ status: 'asleep' }, { playing: false });
  await userEvent.click(screen.getByRole('button', { name: 'Rejoin' }));
  expect(actions.rejoin).toHaveBeenCalledWith();
});

test('explains why I hear another song than the others', () => {
  show({ status: 'unplayable' });
  expect(screen.getByRole('heading').textContent).toBe('Spotify does not play this song for you');
  expect(screen.queryByRole('button')).toBeNull();
});

test('lets me try again when Spotify does not answer', async () => {
  const actions = show({ status: 'unreachable' });
  await userEvent.click(screen.getByRole('button', { name: 'Rejoin' }));
  expect(actions.rejoin).toHaveBeenCalledOnce();
});

test('lets me choose between my devices', async () => {
  vi.spyOn(api, 'devices').mockResolvedValue([
    { id: '1', name: 'Phone', type: 'Smartphone' },
    { id: '2', name: 'Kitchen', type: 'Speaker' },
  ]);
  const actions = show({ status: 'no_device' });
  await userEvent.click(await screen.findByRole('button', { name: 'Kitchen' }));
  expect(actions.rejoin).toHaveBeenCalledWith('2');
});

test('looks for devices for ten minutes, or when I ask for it', async () => {
  vi.useFakeTimers();
  const passes = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
  const devices = vi.spyOn(api, 'devices').mockResolvedValue([]);
  devices.mockClear();
  show({ status: 'no_device' });
  await passes(600_000);
  await passes(3_600_000);
  expect(devices.mock.calls.length).toBeLessThan(65);

  devices.mockResolvedValue([{ id: '1', name: 'Phone', type: 'Smartphone' }]);
  fireEvent.click(screen.getByRole('button', { name: 'Look again' }));
  await passes(0);
  expect(screen.getByRole('button', { name: 'Phone' })).toBeTruthy();
  vi.useRealTimers();
});

test('returns to the room after a new login', () => {
  show({ status: 'login_expired' });
  expect(screen.getByRole('link').getAttribute('href')).toBe('/api/auth/login?next=%2Fr%2FABCDE23456');
});
