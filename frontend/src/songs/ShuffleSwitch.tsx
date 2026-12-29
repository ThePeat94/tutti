import { IconArrowsShuffle } from '@tabler/icons-react';
import { IconButton } from '../ui/Button.tsx';
import styles from './ShuffleSwitch.module.css';
import { useShuffle } from './useShuffle.ts';

export function ShuffleSwitch() {
  const [shuffle, setShuffle] = useShuffle();
  return (
    <span className={styles.switch}>
      <IconButton
        label="Play playlists in a random order"
        aria-pressed={shuffle}
        onClick={() => setShuffle(!shuffle)}
      >
        <IconArrowsShuffle size={26} />
      </IconButton>
    </span>
  );
}
