import { screen } from '@testing-library/react';
import { expect, test } from 'vitest';
import { listener, renderInRoom } from './fixtures.tsx';
import { Listeners } from './Listeners.tsx';

const names = ['Ada', 'Ben', 'Cleo', 'Dana', 'Emil'];

test('shows how far everyone is off', () => {
  renderInRoom(<Listeners />, {
    listeners: [
      listener('Ada', { driftMs: 200 }),
      listener('Ben', { driftMs: -1300 }),
      listener('Cleo', { status: 'paused' }),
    ],
  });
  expect(screen.getByRole('heading').textContent).toBe('2 of 3 listening');
  const people = screen.getAllByRole('listitem').map((item) => item.textContent);
  expect(people).toEqual(['AYouIn sync', 'BBen1.3 s behind', 'CCleoPaused', 'Invite']);
});

test('nobody can be invited into a full room', () => {
  renderInRoom(<Listeners />, { listeners: names.map((name) => listener(name)) });
  expect(screen.queryByRole('button', { name: 'Invite' })).toBeNull();
});
