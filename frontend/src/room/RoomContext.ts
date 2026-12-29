import { createContext, useCallback, useContext, useMemo } from 'react';
import type { Listener, Me, QueueItem, RoomApi } from '../api.ts';
import { inkOf } from '../ui/Discs.tsx';
import type { LiveRoom } from './useRoom.ts';

export type Person = Listener & { ink: string };

type RoomValue = {
  room: LiveRoom;
  actions: RoomApi;
  people: Person[];
  myself: Person | undefined;
  /** What comes after the current song, in the order of the room. */
  upcoming: QueueItem[];
  /** My part of it. */
  mine: QueueItem[];
  /** The address of a page in this room. */
  linkTo: (page?: string) => string;
};

export const RoomContext = createContext<RoomValue | null>(null);

export function useRoomValue(room: LiveRoom, me: Pick<Me, 'id'>, actions: RoomApi): RoomValue {
  const { queue, listeners } = room;
  const songs = useMemo(() => {
    const upcoming = queue.slice(1);
    return { upcoming, mine: upcoming.filter((item) => item.addedBy === me.id) };
  }, [queue, me.id]);
  const people = listeners.map((listener, index) => ({ ...listener, ink: inkOf(index) }));
  const linkTo = useCallback((page = '') => `/r/${room.code}${page && `/${page}`}`, [room.code]);
  return { room, actions, people, myself: people.find(({ id }) => id === me.id), ...songs, linkTo };
}

export function useCurrentRoom() {
  const value = useContext(RoomContext);
  if (!value) throw new Error('useCurrentRoom needs a RoomContext');
  return value;
}
