import { useEffect } from 'react';
import { closestTurn, type Tint, tintOf } from './tint.ts';

const size = 24;
const known = new Map<string, Tint>();
let hue = 285;

/** Colors the whole app like the cover of the current song. */
export function useTint(imageUrl: string | undefined) {
  useEffect(() => {
    if (!imageUrl) return;
    let current = true;
    load(imageUrl).then(
      (tint) => current && apply(tint),
      () => {}, // the colors of the last song are fine as well
    );
    return () => {
      current = false;
    };
  }, [imageUrl]);
}

async function load(imageUrl: string): Promise<Tint> {
  const before = known.get(imageUrl);
  if (before) return before;
  const image = new Image(size, size);
  image.crossOrigin = 'anonymous';
  image.src = imageUrl;
  await image.decode();
  const canvas = Object.assign(document.createElement('canvas'), { width: size, height: size });
  const context = canvas.getContext('2d', { willReadFrequently: true });
  if (!context) throw new Error('no canvas');
  context.drawImage(image, 0, 0, size, size);
  const tint = tintOf(context.getImageData(0, 0, size, size).data);
  known.set(imageUrl, tint);
  return tint;
}

function apply(tint: Tint) {
  hue = closestTurn(hue, tint.hue);
  const root = document.documentElement;
  root.style.setProperty('--hue', String(hue));
  root.style.setProperty('--dye', tint.dye.toFixed(2));
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', `oklch(0.38 ${(0.1 * tint.dye).toFixed(3)} ${hue})`);
}
