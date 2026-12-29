import { render, screen } from '@testing-library/react';
import { expect, test } from 'vitest';
import { listener } from './fixtures.ts';
import { Listeners, offsetOf } from './Listeners.tsx';

test('shows how far everyone is off', () => {
  render(
    <Listeners
      myId="Ada"
      listeners={[
        listener('Ada', { driftMs: 200 }),
        listener('Ben', { driftMs: -1300 }),
        listener('Cleo', { status: 'paused' }),
      ]}
    />,
  );
  expect(screen.getByRole('heading').textContent).toBe('2 of 3 listening');
  expect(screen.getAllByRole('listitem').map((item) => item.textContent)).toEqual([
    'Ada (you)In sync',
    'Ben1.3 s behind',
    'CleoPaused',
  ]);
});

test('large differences stay inside the frame', () => {
  expect(offsetOf(1000)).toBe(0.5);
  expect(offsetOf(-60_000)).toBe(-1.6);
});
