import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import type { Room } from '../api.ts';
import { meKey } from '../useMe.ts';

export type LiveRoom = Room & { receivedAt: number };

/** Follows the room. The browser reconnects on its own after a lost connection. */
export function useRoom(code: string) {
  const [room, setRoom] = useState<LiveRoom | null>(null);
  const [connected, setConnected] = useState(true);
  const queryClient = useQueryClient();

  useEffect(() => {
    const events = new EventSource(`/api/rooms/${code}/events`);
    const checkMembership = () => queryClient.invalidateQueries({ queryKey: meKey });
    events.onmessage = (event) => {
      setRoom({ ...JSON.parse(event.data), receivedAt: Date.now() });
      setConnected(true);
    };
    events.onerror = () => {
      setConnected(false);
      if (events.readyState === EventSource.CLOSED) checkMembership();
    };
    events.addEventListener('left', checkMembership);
    return () => events.close();
  }, [code, queryClient]);

  return { room, connected };
}

/** Where the song is now. The clock of this device may be wrong, only the time since the message counts. */
export function positionOf(room: LiveRoom, now: number) {
  const duration = room.queue[0]?.durationMs ?? 0;
  const position = room.positionMs + (room.playing ? now - room.receivedAt : 0);
  return Math.min(Math.max(0, position), duration);
}

export function useNow(active: boolean) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    setNow(Date.now());
    if (!active) return;
    const timer = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(timer);
  }, [active]);
  return now;
}
