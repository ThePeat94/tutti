import type { ReactNode } from 'react';
import type { Track } from '../api.ts';
import styles from './TrackRow.module.css';

type Props = { track: Track; note?: ReactNode; current?: boolean; children?: ReactNode };

export function TrackRow({ track, note, current = false, children }: Props) {
  return (
    <div className={styles.row} aria-current={current || undefined}>
      <img src={track.imageUrl} alt="" width={48} height={48} loading="lazy" draggable={false} />
      <div className={styles.text}>
        <p className={styles.title}>{track.title}</p>
        <p className={styles.artists}>
          {note}
          {track.artists}
        </p>
      </div>
      {children}
    </div>
  );
}
