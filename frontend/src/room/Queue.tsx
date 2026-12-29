import { IconArrowBarToUp, IconArrowsShuffle, IconX } from '@tabler/icons-react';
import { useState } from 'react';
import type { Listener, QueueItem, RoomApi } from '../api.ts';
import { Button, IconButton } from '../ui/Button.tsx';
import { inkOf } from '../ui/Discs.tsx';
import { useAttempt } from '../ui/notice.tsx';
import styles from './Queue.module.css';
import { TrackRow } from './TrackRow.tsx';

type Props = { upcoming: QueueItem[]; listeners: Listener[]; myId: string; actions: RoomApi };

export function Queue({ upcoming, listeners, myId, actions }: Props) {
  const attempt = useAttempt();
  const [onlyMine, setOnlyMine] = useState(false);
  const mine = upcoming.filter((item) => item.addedBy === myId);
  const shared = mine.length < upcoming.length;
  if (upcoming.length === 0) return null;
  return (
    <section aria-labelledby="queue">
      <header className={styles.header}>
        <h2 id="queue">Up next</h2>
        {shared && (
          <Button look="quiet" aria-pressed={onlyMine} onClick={() => setOnlyMine(!onlyMine)}>
            Only mine
          </Button>
        )}
        {mine.length > 1 && (
          <IconButton label="Shuffle your songs" onClick={() => attempt(actions.shuffle)}>
            <IconArrowsShuffle size={22} />
          </IconButton>
        )}
      </header>
      {onlyMine && mine.length === 0 && (
        <p className={styles.hint}>None of your songs are waiting. Add some to get your turn.</p>
      )}
      <ol>
        {(onlyMine ? mine : upcoming).map((item) => {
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
                {item.addedBy === myId && item !== mine[0] && (
                  <IconButton
                    label={`Move ${item.title} to the top of your songs`}
                    onClick={() => attempt(() => actions.move(item.itemId, 0))}
                  >
                    <IconArrowBarToUp size={20} />
                  </IconButton>
                )}
                {item.addedBy === myId && (
                  <IconButton
                    label={`Remove ${item.title}`}
                    onClick={() => attempt(() => actions.remove(item.itemId))}
                  >
                    <IconX size={20} />
                  </IconButton>
                )}
              </div>
            </TrackRow>
          );
        })}
      </ol>
    </section>
  );
}
