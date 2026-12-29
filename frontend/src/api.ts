export type Me = { id: string; name: string; imageUrl: string; room: string };

export type Track = {
  id: string;
  title: string;
  artists: string;
  imageUrl: string;
  coverUrl: string;
  durationMs: number;
};

export type QueueItem = Track & { itemId: string; addedBy: string; fromSpotify: boolean };

export type Playlist = { id: string; name: string; imageUrl: string; tracks: number };

/** `next` is the offset of the following page, or 0 after the last one. */
export type PlaylistPage = { tracks: Track[]; total: number; next: number };

/** The saved songs of a person open like a playlist. */
export const likedSongs = 'liked';

export const maxPeople = 5;

export type Device = { id: string; name: string; type: string };

export type Status =
  | 'ready'
  | 'syncing'
  | 'in_sync'
  | 'no_device'
  | 'paused'
  | 'elsewhere'
  | 'asleep'
  | 'unreachable'
  | 'unplayable'
  | 'login_expired'
  | 'not_allowed'
  | 'no_premium';

export type Listener = {
  id: string;
  name: string;
  imageUrl: string;
  status: Status;
  driftMs: number;
  device: string;
};

export type Room = {
  code: string;
  serverTime: number;
  playing: boolean;
  positionMs: number;
  queue: QueueItem[];
  listeners: Listener[];
};

/** `startId` is the song that comes first, `offset` the page of the playlist that contains it. */
export type PlaylistOrder = { shuffle: boolean; startId?: string; offset?: number };

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(`/api${path}`, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  }).catch(() => {
    throw new ApiError(0, 'offline', 'The server does not answer. Check your connection.');
  });
  if (response.status === 204) return undefined as T;
  const content = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new ApiError(
      response.status,
      content.code ?? 'failed',
      content.message ?? 'That did not work. Try again.',
    );
  }
  return content;
}

export const loginUrl = (next: string) => `/api/auth/login?next=${encodeURIComponent(next)}`;

export const api = {
  me: () => request<Me>('GET', '/me'),
  logout: () => request<void>('POST', '/auth/logout'),
  search: (text: string) => request<Track[]>('GET', `/search?q=${encodeURIComponent(text)}`),
  playlists: () => request<Playlist[]>('GET', '/playlists'),
  playlistPage: (id: string, offset: number) =>
    request<PlaylistPage>('GET', `/playlists/${encodeURIComponent(id)}/tracks?offset=${offset}`),
  devices: () => request<Device[]>('GET', '/devices'),
  createRoom: () => request<{ code: string }>('POST', '/rooms'),
  join: (code: string) => request<void>('POST', `/rooms/${encodeURIComponent(code)}/join`),
};

export function roomApi(code: string) {
  const post = <T = void>(path: string, body?: unknown, signal?: AbortSignal) =>
    request<T>('POST', `/rooms/${code}${path}`, body, signal);
  return {
    leave: () => post('/leave'),
    play: () => post('/play'),
    pause: () => post('/pause'),
    skip: (itemId: string) => post('/skip', { itemId }),
    seek: (itemId: string, positionMs: number) => post('/seek', { itemId, positionMs }),
    rejoin: (deviceId = '') => post('/rejoin', { deviceId }),
    /** Replaces the current song. */
    playTrack: (id: string, signal?: AbortSignal) => post('/queue', { trackIds: [id], play: true }, signal),
    playPlaylist: (playlistId: string, order: PlaylistOrder, signal?: AbortSignal) =>
      post('/queue', { playlistId, ...order, play: true }, signal),
    playItem: (itemId: string, signal?: AbortSignal) => post(`/queue/${itemId}/play`, undefined, signal),
    addTrack: (id: string) => post<{ added: number }>('/queue', { trackIds: [id] }),
    addPlaylist: (playlistId: string, shuffle: boolean) =>
      post<{ added: number }>('/queue', { playlistId, shuffle }),
    shuffle: () => post('/queue/shuffle'),
    move: (itemId: string, position: number) => post(`/queue/${itemId}/move`, { position }),
    clear: () => request<void>('DELETE', `/rooms/${code}/queue`),
    remove: (itemId: string) => request<void>('DELETE', `/rooms/${code}/queue/${itemId}`),
  };
}

export type RoomApi = ReturnType<typeof roomApi>;
