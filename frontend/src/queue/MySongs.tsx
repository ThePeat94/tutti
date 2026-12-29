import { IconArrowBarToUp, IconGripVertical, IconX } from '@tabler/icons-react';
import { useEffect, useMemo, useState } from 'react';
import type { QueueItem } from '../api.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { TrackRow } from '../songs/TrackRow.tsx';
import { IconButton } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { Swipeable } from '../ui/Swipeable.tsx';
import styles from './MySongs.module.css';
import page from './QueuePage.module.css';
import { FromSpotify } from './QueuePage.tsx';
import { useReorder } from './useReorder.ts';

export function MySongs() {
  const { songs, move, remove } = useMySongs();
  const { handle, offsetOf, draggedId } = useReorder(
    songs.map(({ itemId }) => itemId),
    move,
  );
  if (songs.length === 0) {
    return (
      <p className={page.empty}>
        None of your songs are waiting. Add some to get your turn, here or with “Add to queue” in your Spotify
        app.
      </p>
    );
  }
  return (
    <ol aria-label="My songs" className={draggedId ? styles.reordering : ''}>
      {songs.map((item, index) => (
        <li
          key={item.itemId}
          className={`${styles.song} ${item.itemId === draggedId ? styles.dragged : ''}`}
          style={{ translate: `0 ${offsetOf(index)}px` }}
        >
          <Swipeable
            onRight={
              index > 0
                ? {
                    label: 'Play first',
                    icon: <IconArrowBarToUp size={22} />,
                    run: () => move(item.itemId, 0),
                  }
                : undefined
            }
            onLeft={{ label: 'Remove', icon: <IconX size={22} />, run: () => remove(item.itemId) }}
          >
            <TrackRow
              track={item}
              start={(actions, signal) => actions.playItem(item.itemId, signal)}
              note={<FromSpotify item={item} />}
            >
              <IconButton label={`Remove ${item.title}`} onClick={() => remove(item.itemId)}>
                <IconX size={20} />
              </IconButton>
              <button
                type="button"
                className={styles.handle}
                aria-label={`Move ${item.title}, place ${index + 1} of ${songs.length}`}
                aria-keyshortcuts="ArrowUp ArrowDown Home End"
                title="Drag to move, or use the arrow keys"
                {...handle(item.itemId)}
              >
                <IconGripVertical size={22} />
              </button>
            </TrackRow>
          </Swipeable>
        </li>
      ))}
    </ol>
  );
}

/** Shows changes at once and goes back to what the server says afterwards. */
function useMySongs() {
  const { mine, actions } = useCurrentRoom();
  const attempt = useAttempt();
  const [changed, setChanged] = useState<QueueItem[] | null>(null);
  useEffect(() => setChanged(null), [mine]);
  const songs = useMemo(() => changed ?? mine, [changed, mine]);
  const show = async (next: QueueItem[], action: () => Promise<void>) => {
    setChanged(next);
    if (!(await attempt(action))) setChanged(null);
  };
  return {
    songs,
    move: (itemId: string, to: number) => {
      const others = songs.filter((item) => item.itemId !== itemId);
      const moved = songs.filter((item) => item.itemId === itemId);
      return show([...others.slice(0, to), ...moved, ...others.slice(to)], () => actions.move(itemId, to));
    },
    remove: (itemId: string) =>
      show(
        songs.filter((item) => item.itemId !== itemId),
        () => actions.remove(itemId),
      ),
  };
}
