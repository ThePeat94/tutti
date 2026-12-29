/** The color of a cover: a hue in degrees and how colorful it is, from 0 to 1. */
export type Tint = { hue: number; dye: number };

const sectors = 24;

/** Finds the color that stands out in a picture. Large grey areas do not count. */
export function tintOf(pixels: Uint8ClampedArray): Tint {
  const found = Array.from({ length: sectors }, () => ({ a: 0, b: 0, chroma: 0 }));
  for (let i = 0; i < pixels.length; i += 4) {
    const [a, b] = toOklab(pixels[i] as number, pixels[i + 1] as number, pixels[i + 2] as number);
    const chroma = Math.hypot(a, b);
    const sector = found[Math.floor((degrees(a, b) / 360) * sectors) % sectors];
    if (!sector) continue;
    sector.a += a;
    sector.b += b;
    sector.chroma += chroma;
  }
  const best = found.reduce((most, sector) => (sector.chroma > most.chroma ? sector : most));
  const average = best.chroma / (pixels.length / 4);
  const hue = Math.round(degrees(best.a, best.b));
  return { hue, dye: Math.min(1, average / 0.03) * strengthOf(hue) };
}

/** Dark yellow and lime look like mud, so they only color the app a little. */
const strengthOf = (hue: number) => 1 - 0.65 * Math.exp(-(((hue - 110) / 28) ** 2));

/** Continues in the direction of the shorter way, because 350 and 10 are neighbors. */
export function closestTurn(from: number, to: number) {
  return from + ((((to - from) % 360) + 540) % 360) - 180;
}

const degrees = (a: number, b: number) => ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;

function toOklab(red: number, green: number, blue: number): [a: number, b: number] {
  const [r, g, b] = [red, green, blue].map((value) => {
    const share = value / 255;
    return share <= 0.04045 ? share / 12.92 : ((share + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}
