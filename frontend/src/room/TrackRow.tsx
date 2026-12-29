import type { ReactNode } from 'react';
import type { Track } from '../api.ts';
import styles from './TrackRow.module.css';

export function TrackRow({ track, children }: { track: Track; children: ReactNode }) {
  return (
    <li className={styles.row}>
      <img src={track.imageUrl} alt="" width={48} height={48} loading="lazy" />
      <div className={styles.text}>
        <p className={styles.title}>{track.title}</p>
        <p className={styles.artists}>{track.artists}</p>
      </div>
      {children}
    </li>
  );
}
