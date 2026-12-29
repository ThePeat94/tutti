import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import { roomApi } from '../api.ts';
import { NoticeProvider } from '../ui/notice.tsx';
import { listener, song } from './fixtures.ts';
import { Queue } from './Queue.tsx';

const upcoming = [
  song('Harbour Lights', { addedBy: 'Ben' }),
  song('Copper Sky'),
  song('Night Bus Home', { addedBy: 'Ben' }),
  song('Intermission'),
];

function show(items = upcoming, change = {}) {
  const actions = { ...roomApi('ABC'), ...change };
  render(
    <NoticeProvider>
      <Queue upcoming={items} listeners={[listener('Ada'), listener('Ben')]} myId="Ada" actions={actions} />
    </NoticeProvider>,
  );
}

const titles = () => screen.queryAllByRole('listitem').map((row) => row.querySelector('p')?.textContent);

test('shows the own songs without the ones of the others', async () => {
  show();
  expect(titles()).toEqual(['Harbour Lights', 'Copper Sky', 'Night Bus Home', 'Intermission']);
  await userEvent.click(screen.getByRole('button', { name: 'Only mine' }));
  expect(titles()).toEqual(['Copper Sky', 'Intermission']);
});

test('only the own songs can be moved to the top', async () => {
  const moveToTop = vi.fn().mockResolvedValue(undefined);
  show(upcoming, { moveToTop });
  const buttons = screen.getAllByRole('button', { name: /^Move/ });
  expect(buttons).toHaveLength(1);
  await userEvent.click(screen.getByRole('button', { name: 'Move Intermission to the top of your songs' }));
  expect(moveToTop).toHaveBeenCalledWith('item-Intermission');
});

test('shuffles the own songs', async () => {
  const shuffle = vi.fn().mockResolvedValue(undefined);
  show(upcoming, { shuffle });
  await userEvent.click(screen.getByRole('button', { name: 'Shuffle your songs' }));
  expect(shuffle).toHaveBeenCalledOnce();
});

test('there is nothing to filter without other people', () => {
  show([song('Copper Sky')]);
  expect(screen.queryByRole('button', { name: 'Only mine' })).toBeNull();
  expect(screen.queryByRole('button', { name: 'Shuffle your songs' })).toBeNull();
});
