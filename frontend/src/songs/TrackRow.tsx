import type { ReactNode } from 'react';
import type { Track } from '../api.ts';
import { Cover } from '../ui/Cover.tsx';
import styles from './TrackRow.module.css';

type Props = { track: Track; note?: ReactNode; current?: boolean; children?: ReactNode };

export function TrackRow({ track, note, current = false, children }: Props) {
  return (
    <div className={styles.row} aria-current={current || undefined}>
      <Cover url={track.imageUrl} size={48} lazy />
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
