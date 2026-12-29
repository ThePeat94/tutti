import { IconLoader2, IconPlayerPlayFilled } from '@tabler/icons-react';
import { usePlay } from '../room/usePlay.ts';
import styles from './PlayPlaylist.module.css';
import { useShuffle } from './useShuffle.ts';

/** Starts a playlist for everyone, without a look at its songs first. */
export function PlayPlaylist({ id, name, large = false }: { id: string; name: string; large?: boolean }) {
  const { play, starting } = usePlay();
  const [shuffle] = useShuffle();
  const size = large ? 28 : 20;
  return (
    <button
      type="button"
      className={`${styles.play} ${large ? styles.large : ''}`}
      aria-label={`Play ${name}`}
      aria-busy={starting}
      onClick={() => play((actions, signal) => actions.playPlaylist(id, { shuffle }, signal))}
    >
      {starting ? (
        <IconLoader2 size={size} className={styles.loading} />
      ) : (
        <IconPlayerPlayFilled size={size} />
      )}
    </button>
  );
}
