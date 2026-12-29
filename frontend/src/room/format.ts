import type { Listener } from '../api.ts';

export function formatTime(ms: number) {
  const seconds = Math.floor(ms / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}

/** Nobody hears a difference below this when they are in different places. */
const together = 400;

export function statusText({ status, driftMs }: Listener): string {
  switch (status) {
    case 'ready':
      return 'Ready';
    case 'syncing':
      return 'Catching up';
    case 'in_sync':
      if (Math.abs(driftMs) < together) return 'In sync';
      return `${(Math.abs(driftMs) / 1000).toFixed(1)} s ${driftMs < 0 ? 'behind' : 'ahead'}`;
    case 'no_device':
      return 'Spotify is not open';
    case 'paused':
      return 'Paused';
    case 'elsewhere':
      return 'Listening to something else';
    case 'unreachable':
      return 'Spotify does not answer';
    case 'login_expired':
      return 'Login expired';
    case 'not_allowed':
      return 'Not on the allowlist';
    case 'no_premium':
      return 'No Premium';
  }
}

export const isListening = ({ status }: Listener) => status === 'in_sync' || status === 'syncing';
