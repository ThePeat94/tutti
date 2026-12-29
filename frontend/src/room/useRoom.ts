import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import type { Room } from '../api.ts';
import { meKey } from '../useMe.ts';

export type LiveRoom = Room & { receivedAt: number };

/** The server sends something every 20 seconds, even if nothing changes. */
const quiet = 45_000;
const quietWhileHidden = 25_000;

/** Updates only contain the queue when it has changed. */
export const merge = (room: LiveRoom | null, update: Partial<Room>, receivedAt: number) =>
  ({ ...room, ...update, receivedAt }) as LiveRoom;

/** Follows the room and reconnects after a lost connection or when a phone wakes up. */
export function useRoom(code: string) {
  const [room, setRoom] = useState<LiveRoom | null>(null);
  const [connected, setConnected] = useState(true);
  const queryClient = useQueryClient();

  useEffect(() => {
    let events: EventSource;
    let last = Date.now();
    const checkMembership = () => queryClient.invalidateQueries({ queryKey: meKey });
    const connect = () => {
      last = Date.now();
      events = new EventSource(`/api/rooms/${code}/events`);
      events.onmessage = (event) => {
        last = Date.now();
        setRoom((room) => merge(room, JSON.parse(event.data), last));
        setConnected(true);
      };
      events.onerror = () => {
        setConnected(false);
        if (events.readyState === EventSource.CLOSED) checkMembership();
      };
      events.addEventListener('left', checkMembership);
    };
    const reconnectAfter = (silence: number) => {
      // After an answer that is no stream, browsers do not try again themselves.
      const gaveUp = events.readyState === EventSource.CLOSED;
      if (document.hidden || (!gaveUp && Date.now() - last < silence)) return;
      events.close();
      connect();
    };
    // A sleeping phone can keep a connection that is long dead.
    const wake = () => reconnectAfter(quietWhileHidden);

    connect();
    const timer = setInterval(() => reconnectAfter(quiet), 5_000);
    document.addEventListener('visibilitychange', wake);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', wake);
      events.close();
    };
  }, [code, queryClient]);

  return { room, connected };
}

/** Where the song is now. The clock of this device may be wrong, only the time since the message counts. */
export function positionOf(room: LiveRoom, now: number) {
  const duration = room.queue[0]?.durationMs ?? 0;
  const position = room.positionMs + (room.playing ? Math.max(0, now - room.receivedAt) : 0);
  return Math.min(Math.max(0, position), duration);
}

export function useNow(active: boolean, interval = 250) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    setNow(Date.now());
    if (!active) return;
    const timer = setInterval(() => setNow(Date.now()), interval);
    return () => clearInterval(timer);
  }, [active, interval]);
  return now;
}
