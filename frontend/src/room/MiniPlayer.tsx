import { IconPlayerPauseFilled, IconPlayerPlayFilled } from '@tabler/icons-react';
import { Link } from 'react-router';
import { Button, IconButton } from '../ui/Button.tsx';
import { Cover } from '../ui/Cover.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { awayTitles } from './format.ts';
import styles from './MiniPlayer.module.css';
import { useCurrentRoom } from './RoomContext.ts';
import { positionOf, useNow } from './useRoom.ts';

/** Keeps the current song in reach while someone looks for the next one. */
export function MiniPlayer() {
  const { room, actions, myself, linkTo } = useCurrentRoom();
  const attempt = useAttempt();
  const now = useNow(room.playing, 1000);
  const song = room.queue[0];
  if (!song) return null;
  const away = myself && awayTitles[myself.status];
  const canRejoin = room.playing && myself && ['paused', 'elsewhere', 'asleep'].includes(myself.status);
  return (
    <section className={styles.player} aria-label="Now playing">
      <Link to={linkTo()} className={styles.song} aria-label={`Back to ${song.title}`}>
        <Cover url={song.imageUrl} size={44} />
        <span className={styles.text}>
          <strong>{song.title}</strong>
          <span className={away ? styles.away : ''}>{away ?? song.artists}</span>
        </span>
      </Link>
      {canRejoin ? (
        <Button onClick={() => attempt(() => actions.rejoin())}>Rejoin</Button>
      ) : (
        <IconButton
          label={room.playing ? 'Pause for everyone' : 'Play for everyone'}
          onClick={() => attempt(room.playing ? actions.pause : actions.play)}
        >
          {room.playing ? <IconPlayerPauseFilled size={26} /> : <IconPlayerPlayFilled size={26} />}
        </IconButton>
      )}
      <span
        className={styles.progress}
        style={{ '--played': positionOf(room, now) / song.durationMs } as React.CSSProperties}
        aria-hidden="true"
      />
    </section>
  );
}
