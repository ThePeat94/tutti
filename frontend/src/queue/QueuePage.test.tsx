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
const titles = () =>
  screen
    .queryAllByRole('button', { name: /^Play / })
    .map((row) => row.ariaLabel?.match(/^Play (.+) by/)?.[1]);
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

test('a touch plays a song of anyone now', async () => {
  const playItem = vi.fn().mockResolvedValue(undefined);
  show({ playItem });
  await userEvent.click(screen.getByRole('button', { name: 'Play Night Bus Home by Somebody' }));
  expect(playItem).toHaveBeenCalledWith('item-Night Bus Home', expect.anything());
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

/** Rows have no height in these tests, so every pixel counts as one place. */
async function press(title: string) {
  HTMLElement.prototype.setPointerCapture = vi.fn();
  await showMine();
  const handle = screen.getByRole('button', { name: new RegExp(`^Move ${title}`) });
  fireEvent.pointerDown(handle, { clientY: 300 });
  return { handle, dragTo: (clientY: number) => fireEvent.pointerMove(handle, { clientY }) };
}

test('dragging moves a song, touching the handle does not', async () => {
  const move = vi.fn().mockResolvedValue(undefined);
  show({ move });
  const { handle, dragTo } = await press('Copper Sky');
  dragTo(303);
  fireEvent.pointerUp(handle);
  expect(move).not.toHaveBeenCalled();

  fireEvent.pointerDown(handle, { clientY: 300 });
  dragTo(320);
  fireEvent.pointerUp(handle);
  expect(move.mock.calls).toEqual([['item-Copper Sky', 1]]);
});

test('dragging ends when the songs change meanwhile', async () => {
  const move = vi.fn().mockResolvedValue(undefined);
  const update = show({ move });
  const { handle, dragTo } = await press('Copper Sky');
  dragTo(320);
  update({ queue: [...queue, song('Paper Boats')] });
  dragTo(330);
  fireEvent.pointerUp(handle);
  expect(move).not.toHaveBeenCalled();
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
