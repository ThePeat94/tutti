import { IconLoader2, IconPlayerPlayFilled } from '@tabler/icons-react';
import type { ReactNode } from 'react';
import type { Track } from '../api.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { type Start, usePlay } from '../room/usePlay.ts';
import { Cover } from '../ui/Cover.tsx';
import styles from './TrackRow.module.css';

type Props = {
  track: Track;
  /** What happens when someone touches the song. */
  start: Start;
  note?: ReactNode;
  current?: boolean;
  /** Further buttons. */
  children?: ReactNode;
};

/** A song that plays for everyone when someone touches it. */
export function TrackRow({ track, start, note, current = false, children }: Props) {
  const { room } = useCurrentRoom();
  const { play, starting } = usePlay();
  return (
    <div className={styles.row} aria-current={current || undefined}>
      <button
        type="button"
        className={styles.play}
        aria-label={`Play ${track.title} by ${track.artists}`}
        aria-busy={starting}
        onClick={() => play(start)}
      >
        <span className={styles.cover}>
          <Cover url={track.imageUrl} size={48} lazy />
          {starting ? (
            <IconLoader2 size={22} className={styles.loading} />
          ) : current ? (
            <span className={styles.bars} data-playing={room.playing || undefined}>
              <span />
              <span />
              <span />
            </span>
          ) : (
            <IconPlayerPlayFilled size={22} className={styles.hint} />
          )}
        </span>
        <span className={styles.text}>
          <span className={styles.title}>{track.title}</span>
          <span className={styles.artists}>
            {note}
            {track.artists}
          </span>
        </span>
      </button>
      {children}
    </div>
  );
}
