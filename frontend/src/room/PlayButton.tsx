import { IconPlayerPauseFilled, IconPlayerPlayFilled } from '@tabler/icons-react';
import { useAttempt } from '../ui/notice.tsx';
import styles from './PlayButton.module.css';
import { useCurrentRoom } from './RoomContext.ts';

export function PlayButton() {
  const { room, actions } = useCurrentRoom();
  const attempt = useAttempt();
  return (
    <button
      type="button"
      className={styles.play}
      aria-label={room.playing ? 'Pause for everyone' : 'Play for everyone'}
      onClick={() => attempt(room.playing ? actions.pause : actions.play)}
    >
      {room.playing ? <IconPlayerPauseFilled size={34} /> : <IconPlayerPlayFilled size={34} />}
    </button>
  );
}
