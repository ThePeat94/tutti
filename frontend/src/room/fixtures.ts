import type { Listener, QueueItem } from '../api.ts';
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
  durationMs: 180_000,
  addedBy: 'Ada',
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
