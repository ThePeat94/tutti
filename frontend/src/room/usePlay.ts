import { useState } from 'react';
import type { RoomApi } from '../api.ts';
import { useAttempt } from '../ui/notice.tsx';
import { useCurrentRoom } from './RoomContext.ts';

export type Start = (actions: RoomApi, signal: AbortSignal) => Promise<unknown>;

let latest = new AbortController();

/** Starts music for everyone at once. A long playlist takes a moment, and only the last wish counts. */
export function usePlay() {
  const { actions } = useCurrentRoom();
  const attempt = useAttempt();
  const [wish, setWish] = useState<AbortSignal | null>(null);
  const play = async (start: Start) => {
    latest.abort();
    latest = new AbortController();
    const { signal } = latest;
    setWish(signal);
    await attempt(() =>
      start(actions, signal).catch((error) => {
        if (!signal.aborted) throw error;
      }),
    );
    setWish((current) => (current === signal ? null : current));
  };
  return { play, starting: wish !== null };
}
