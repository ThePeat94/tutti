import { IconPlayerPauseFilled, IconPlayerPlayFilled } from '@tabler/icons-react';
import { Discs } from '../ui/Discs.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { isListening } from './format.ts';
import styles from './PlayButton.module.css';
import { useCurrentRoom } from './RoomContext.ts';

const radiiPerSecond = 0.5;
const limit = 1.2;

/** Turns seconds into a distance that shows small differences and stays close to the button. */
export const offsetOf = (driftMs: number) =>
  Math.max(-limit, Math.min(limit, (driftMs / 1000) * radiiPerSecond));

/** Everyone who listens is a light behind the button. Whoever is behind sticks out on the left. */
export function PlayButton() {
  const { room, actions, people } = useCurrentRoom();
  const attempt = useAttempt();
  const lights = people
    .filter(isListening)
    .map(({ id, ink, driftMs }) => ({ id, ink, offset: offsetOf(driftMs) }));
  return (
    <button
      type="button"
      className={styles.play}
      aria-label={room.playing ? 'Pause for everyone' : 'Play for everyone'}
      onClick={() => attempt(room.playing ? actions.pause : actions.play)}
    >
      <span className={styles.lights}>
        <Discs discs={lights.length > 0 ? lights : [{ id: 'nobody', ink: 'var(--accent)', offset: 0 }]} />
      </span>
      {room.playing ? <IconPlayerPauseFilled size={34} /> : <IconPlayerPlayFilled size={34} />}
    </button>
  );
}
