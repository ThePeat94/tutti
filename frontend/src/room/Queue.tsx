import { IconArrowBarToUp, IconX } from '@tabler/icons-react';
import type { Listener, QueueItem, RoomApi } from '../api.ts';
import { IconButton } from '../ui/Button.tsx';
import { inkOf } from '../ui/Discs.tsx';
import { useAttempt } from '../ui/notice.tsx';
import styles from './Queue.module.css';
import { TrackRow } from './TrackRow.tsx';

type Props = { upcoming: QueueItem[]; listeners: Listener[]; actions: RoomApi };

export function Queue({ upcoming, listeners, actions }: Props) {
  const attempt = useAttempt();
  if (upcoming.length === 0) return null;
  return (
    <section aria-labelledby="queue" className={styles.queue}>
      <h2 id="queue">Up next</h2>
      <ol>
        {upcoming.map((item, index) => {
          const adder = listeners.findIndex((listener) => listener.id === item.addedBy);
          return (
            <TrackRow key={item.itemId} track={item}>
              {adder >= 0 && (
                <span
                  role="img"
                  className={styles.adder}
                  style={{ background: inkOf(adder) }}
                  aria-label={`Added by ${listeners[adder]?.name}`}
                  title={`Added by ${listeners[adder]?.name}`}
                />
              )}
              <div className={styles.actions}>
                {index > 0 && (
                  <IconButton
                    label={`Play ${item.title} next`}
                    onClick={() => attempt(() => actions.playNext(item.itemId))}
                  >
                    <IconArrowBarToUp size={20} />
                  </IconButton>
                )}
                <IconButton
                  label={`Remove ${item.title}`}
                  onClick={() => attempt(() => actions.remove(item.itemId))}
                >
                  <IconX size={20} />
                </IconButton>
              </div>
            </TrackRow>
          );
        })}
      </ol>
    </section>
  );
}
