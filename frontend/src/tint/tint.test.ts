import { expect, test } from 'vitest';
import { closestTurn, tintOf } from './tint.ts';

const picture = (...areas: [count: number, r: number, g: number, b: number][]) =>
  new Uint8ClampedArray(
    areas.flatMap(([count, ...rgb]) =>
      Array(count)
        .fill([...rgb, 255])
        .flat(),
    ),
  );

test('a color stands out from a large grey area', () => {
  const { hue, dye } = tintOf(picture([70, 40, 40, 40], [30, 220, 30, 30], [5, 30, 30, 220]));
  expect(hue).toBeGreaterThan(20);
  expect(hue).toBeLessThan(35);
  expect(dye).toBeCloseTo(1);
});

test('a black and white cover stays grey', () => {
  expect(tintOf(picture([50, 0, 0, 0], [50, 255, 255, 255])).dye).toBeLessThan(0.01);
});

test('dark yellow does not look like mud', () => {
  expect(tintOf(picture([50, 200, 230, 60])).dye).toBeLessThan(0.5);
  expect(tintOf(picture([50, 30, 80, 200])).dye).toBeGreaterThan(0.95);
});

test('hues change the shorter way round', () => {
  expect(closestTurn(350, 10)).toBe(370);
  expect(closestTurn(10, 350)).toBe(-10);
  expect(closestTurn(370, 20)).toBe(380);
});
