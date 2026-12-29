import { useSyncExternalStore } from 'react';

const key = 'shuffle';
const listeners = new Set<() => void>();
let shuffle = false;
try {
  shuffle = localStorage.getItem(key) === 'on';
} catch {
  // Some browsers forbid it, then the choice only lasts as long as the page.
}

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

function setShuffle(next: boolean) {
  shuffle = next;
  try {
    localStorage.setItem(key, next ? 'on' : 'off');
  } catch {}
  for (const listener of listeners) listener();
}

/** Whether playlists start in a random order. Like in Spotify, the choice stays for the next one. */
export const useShuffle = () => [useSyncExternalStore(subscribe, () => shuffle), setShuffle] as const;
