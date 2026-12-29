import { expect, test } from 'vitest';
import { room } from './fixtures.ts';
import { positionOf } from './useRoom.ts';

test('the position moves on while the room plays', () => {
  const live = room({ positionMs: 10_000, receivedAt: 1_000 });
  expect(positionOf(live, 6_000)).toBe(15_000);
  expect(positionOf({ ...live, playing: false }, 6_000)).toBe(10_000);
});

test('the position stays within the song', () => {
  expect(positionOf(room({ positionMs: -600 }), 0)).toBe(0);
  expect(positionOf(room({ positionMs: 179_000 }), 60_000)).toBe(180_000);
  expect(positionOf(room({ queue: [] }), 60_000)).toBe(0);
});
