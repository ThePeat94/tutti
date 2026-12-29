import {
  IconPlayerPauseFilled,
  IconPlayerPlayFilled,
  IconPlayerSkipForwardFilled,
} from '@tabler/icons-react';
import { useState } from 'react';
import type { RoomApi } from '../api.ts';
import { IconButton } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { formatTime } from './format.ts';
import styles from './NowPlaying.module.css';
import { type LiveRoom, positionOf, useNow } from './useRoom.ts';

export function NowPlaying({ room, actions }: { room: LiveRoom; actions: RoomApi }) {
  const attempt = useAttempt();
  const song = room.queue[0];
  if (!song) {
    return (
      <section className={styles.empty}>
        <h1>What do you want to hear?</h1>
        <p>Add a song or one of your playlists. Then press play, and it starts for everyone.</p>
      </section>
    );
  }
  return (
    <section className={styles.nowPlaying} aria-label="Now playing">
      <img className={styles.cover} src={song.imageUrl} alt="" width={300} height={300} />
      <div className={styles.details}>
        <h1>
          <a href={`https://open.spotify.com/track/${song.id}`} target="_blank" rel="noreferrer">
            {song.title}
          </a>
        </h1>
        <p className={styles.artists}>{song.artists}</p>
        <Progress key={song.itemId} room={room} actions={actions} />
        <div className={styles.controls}>
          <button
            type="button"
            className={styles.play}
            aria-label={room.playing ? 'Pause for everyone' : 'Play for everyone'}
            onClick={() => attempt(room.playing ? actions.pause : actions.play)}
          >
            {room.playing ? <IconPlayerPauseFilled size={30} /> : <IconPlayerPlayFilled size={30} />}
          </button>
          <IconButton label="Skip for everyone" onClick={() => attempt(() => actions.skip(song.itemId))}>
            <IconPlayerSkipForwardFilled size={26} />
          </IconButton>
        </div>
      </div>
    </section>
  );
}

function Progress({ room, actions }: { room: LiveRoom; actions: RoomApi }) {
  const attempt = useAttempt();
  const now = useNow(room.playing);
  const [target, setTarget] = useState<number | null>(null);
  const song = room.queue[0];
  if (!song) return null;

  const position = target ?? positionOf(room, Math.max(now, room.receivedAt));
  // Only the final position counts. Every step on the way would interrupt everyone's music.
  const commit = async () => {
    if (target === null) return;
    await attempt(() => actions.seek(song.itemId, target));
    setTarget(null);
  };
  return (
    <div className={styles.progress}>
      <input
        type="range"
        aria-label="Position in the song"
        aria-valuetext={formatTime(position)}
        min={0}
        max={song.durationMs}
        step={1000}
        value={position}
        style={{ '--played': `${(position / song.durationMs) * 100}%` } as React.CSSProperties}
        onChange={(event) => setTarget(event.target.valueAsNumber)}
        onPointerUp={commit}
        onKeyUp={commit}
        onBlur={commit}
      />
      <span>{formatTime(position)}</span>
      <span>{formatTime(song.durationMs)}</span>
    </div>
  );
}
