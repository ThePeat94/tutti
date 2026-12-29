import type { Listener, Status } from '../api.ts';

export function formatTime(ms: number) {
  const seconds = Math.floor(ms / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}

/** How long it takes until a song begins. */
export function formatWait(ms: number) {
  const minutes = Math.round(ms / 60_000);
  if (minutes < 1) return 'soon';
  if (minutes < 60) return `${minutes} min`;
  return `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
}

export const countSongs = (count: number) => `${count} ${count === 1 ? 'song' : 'songs'}`;

/** Nobody hears a difference below this when they are in different places. */
const together = 400;

export function statusText({ status, driftMs }: Listener): string {
  switch (status) {
    case 'ready':
      return 'Ready';
    case 'syncing':
      return 'Syncing';
    case 'in_sync':
      if (Math.abs(driftMs) < together) return 'In sync';
      return `${(Math.abs(driftMs) / 1000).toFixed(1)} s ${driftMs < 0 ? 'behind' : 'ahead'}`;
    case 'no_device':
      return 'Spotify closed';
    case 'paused':
      return 'Paused';
    case 'elsewhere':
      return 'Elsewhere';
    case 'asleep':
      return 'Asleep';
    case 'unplayable':
      return 'Other song';
    case 'unreachable':
      return 'No answer';
    case 'login_expired':
      return 'Login expired';
    case 'not_allowed':
      return 'Not allowed';
    case 'no_premium':
      return 'No Premium';
  }
}

/** What to tell people whose own app does not follow the room. */
export const awayTitles: Partial<Record<Status, string>> = {
  no_device: 'Open Spotify to listen',
  paused: 'You paused the music',
  elsewhere: 'You are listening to something else',
  asleep: 'You have not listened for hours',
  unplayable: 'Spotify does not play this song for you',
  unreachable: 'Spotify does not answer',
  login_expired: 'Your Spotify login has expired',
  not_allowed: 'Spotify does not let you in yet',
  no_premium: 'You need Spotify Premium',
};

export const isListening = ({ status }: Listener) => status === 'in_sync' || status === 'syncing';
