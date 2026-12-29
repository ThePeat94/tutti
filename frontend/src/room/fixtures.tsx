import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router';
import { type Listener, type QueueItem, type RoomApi, roomApi } from '../api.ts';
import { NoticeProvider } from '../ui/notice.tsx';
import { RoomContext, useRoomValue } from './RoomContext.ts';
import type { LiveRoom } from './useRoom.ts';

export const listener = (id: string, change: Partial<Listener> = {}): Listener => ({
  id,
  name: id,
  imageUrl: '',
  status: 'in_sync',
  driftMs: 0,
  device: 'Phone',
  ...change,
});

export const song = (title: string, change: Partial<QueueItem> = {}): QueueItem => ({
  id: title,
  itemId: `item-${title}`,
  title,
  artists: 'Somebody',
  imageUrl: '',
  coverUrl: '',
  durationMs: 180_000,
  addedBy: 'Ada',
  fromSpotify: false,
  ...change,
});

export const room = (change: Partial<LiveRoom> = {}): LiveRoom => ({
  code: 'ABCDE23456',
  serverTime: 0,
  receivedAt: 0,
  playing: true,
  positionMs: 0,
  queue: [song('Copper Sky')],
  listeners: [listener('Ada')],
  ...change,
});

/** Shows a part of the room to Ada. The result changes the room. */
export function renderInRoom(content: ReactNode, change: Partial<LiveRoom> = {}, api: Partial<RoomApi> = {}) {
  const actions = { ...roomApi(room().code), ...api };
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  function Room({ live }: { live: LiveRoom }) {
    return <RoomContext value={useRoomValue(live, { id: 'Ada' }, actions)}>{content}</RoomContext>;
  }
  const page = (live: LiveRoom) => (
    <QueryClientProvider client={client}>
      <NoticeProvider>
        <MemoryRouter>
          <Room live={live} />
        </MemoryRouter>
      </NoticeProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(page(room(change)));
  return (next: Partial<LiveRoom>) => rerender(page(room({ ...change, ...next })));
}
