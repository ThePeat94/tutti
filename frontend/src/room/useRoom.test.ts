import { expect, test } from 'vitest';
import { room, song } from './fixtures.tsx';
import { merge, positionOf } from './useRoom.ts';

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

test('the queue stays when an update comes without it', () => {
  const before = room();
  const after = merge(before, { playing: false, positionMs: 5_000 }, 7);
  expect(after).toEqual({ ...before, playing: false, positionMs: 5_000, receivedAt: 7 });
  expect(after.queue).toBe(before.queue);
  expect(merge(after, { queue: [song('Encore')] }, 8).queue).toHaveLength(1);
});
