import { fireEvent, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import { listener, renderInRoom, song } from '../room/fixtures.tsx';
import { QueuePage } from './QueuePage.tsx';

const queue = [
  song('Encore'),
  song('Harbour Lights', { addedBy: 'Ben' }),
  song('Copper Sky', { fromSpotify: true }),
  song('Night Bus Home', { addedBy: 'Ben' }),
  song('Intermission'),
];

const show = (actions = {}) =>
  renderInRoom(
    <QueuePage />,
    { queue, playing: false, positionMs: 60_000, listeners: [listener('Ada'), listener('Ben')] },
    actions,
  );
const titles = () => screen.queryAllByRole('listitem').map((row) => row.querySelector('p')?.textContent);
const showMine = () => userEvent.click(screen.getByRole('button', { name: 'My songs 2' }));

test('shows when the songs of everyone begin', () => {
  show();
  expect(screen.getAllByRole('listitem').map((row) => row.textContent)).toEqual([
    'Harbour LightsSomebody2 minB',
    'Copper SkySomebody5 minA',
    'Night Bus HomeSomebody8 minB',
    'IntermissionSomebody11 minA',
  ]);
  expect(screen.getAllByRole('img', { name: 'Queued in Spotify' })).toHaveLength(1);
});

test('only the own songs can be changed', async () => {
  const remove = vi.fn().mockResolvedValue(undefined);
  show({ remove });
  expect(screen.queryByRole('button', { name: /Remove|Move|Shuffle/ })).toBeNull();
  await showMine();
  expect(titles()).toEqual(['Copper Sky', 'Intermission']);
  await userEvent.click(screen.getByRole('button', { name: 'Remove Copper Sky' }));
  expect(remove).toHaveBeenCalledWith('item-Copper Sky');
  expect(titles()).toEqual(['Intermission']);
});

test('the arrow keys move a song', async () => {
  const move = vi.fn().mockResolvedValue(undefined);
  show({ move });
  await showMine();
  screen.getByRole('button', { name: /^Move Intermission/ }).focus();
  await userEvent.keyboard('{ArrowDown}{ArrowUp}');
  expect(move.mock.calls).toEqual([['item-Intermission', 0]]);
  expect(titles()).toEqual(['Intermission', 'Copper Sky']);
});

test('a move that fails is taken back', async () => {
  show({ move: vi.fn().mockRejectedValue(new Error('No connection')) });
  await showMine();
  screen.getByRole('button', { name: /^Move Intermission/ }).focus();
  await userEvent.keyboard('{ArrowUp}');
  expect((await screen.findByRole('status')).textContent).toBe('No connection');
  expect(titles()).toEqual(['Copper Sky', 'Intermission']);
});

test('shuffles the own songs', async () => {
  const shuffle = vi.fn().mockResolvedValue(undefined);
  show({ shuffle });
  await showMine();
  await userEvent.click(screen.getByRole('button', { name: 'Shuffle your songs' }));
  expect(shuffle).toHaveBeenCalledOnce();
});

test('dragging a song by its handle does not swipe it away', async () => {
  const actions = {
    move: vi.fn().mockResolvedValue(undefined),
    remove: vi.fn().mockResolvedValue(undefined),
  };
  show(actions);
  await showMine();
  const handle = screen.getByRole('button', { name: /^Move Copper Sky/ });
  vi.spyOn(handle.closest('li') as HTMLElement, 'getBoundingClientRect').mockReturnValue(
    new DOMRect(0, 0, 300, 64),
  );
  const at = (clientX: number, clientY: number) => ({
    pointerId: 1,
    pointerType: 'touch',
    isPrimary: true,
    button: 0,
    clientX,
    clientY,
  });
  handle.setPointerCapture = () => {};
  fireEvent.pointerDown(handle, at(300, 200));
  fireEvent.pointerMove(handle, at(240, 210));
  fireEvent.pointerMove(handle, at(180, 260));
  fireEvent.pointerUp(handle, at(180, 260));
  expect(actions.remove).not.toHaveBeenCalled();
  expect(actions.move).toHaveBeenCalledWith('item-Copper Sky', 1);
});
