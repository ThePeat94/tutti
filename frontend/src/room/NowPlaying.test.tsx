import { fireEvent, screen } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { renderInRoom, song } from './fixtures.tsx';
import { NowPlaying } from './NowPlaying.tsx';

function show() {
  const seek = vi.fn().mockResolvedValue(undefined);
  renderInRoom(<NowPlaying />, { playing: false }, { seek });
  const slider = screen.getByRole('slider', { name: 'Position in the song' });
  return { seek, slider, text: () => slider.getAttribute('aria-valuetext') };
}

test('only the place where the finger leaves the slider counts', () => {
  const { seek, slider } = show();
  fireEvent.change(slider, { target: { value: 60_000 } });
  fireEvent.change(slider, { target: { value: 90_000 } });
  expect(seek).not.toHaveBeenCalled();
  fireEvent.pointerUp(slider);
  expect(seek.mock.calls).toEqual([['item-Copper Sky', 90_000]]);
});

test('the slider follows the song again when the page scrolls instead', () => {
  const { seek, slider, text } = show();
  fireEvent.change(slider, { target: { value: 90_000 } });
  expect(text()).toBe('1:30');
  fireEvent.pointerCancel(slider);
  expect(text()).toBe('0:00');
  fireEvent.blur(slider);
  expect(seek).not.toHaveBeenCalled();
});

test('the cover of a song goes away with the song', () => {
  const change = renderInRoom(<NowPlaying />, { queue: [song('Copper Sky', { coverUrl: '/copper.jpg' })] });
  change({ queue: [song('Encore', { coverUrl: '/encore.jpg' })] });
  change({ queue: [song('Intermission', { coverUrl: '/intermission.jpg' })] });
  const covers = [...document.querySelectorAll('img')].map((cover) => cover.getAttribute('src'));
  expect(covers).toEqual(['/intermission.jpg']);
  expect(screen.getAllByRole('slider')).toHaveLength(1);
});
