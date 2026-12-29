import { IconArrowsShuffle, IconBrandSpotify, IconTrash } from '@tabler/icons-react';
import { useState } from 'react';
import type { QueueItem } from '../api.ts';
import { countSongs, formatWait } from '../room/format.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { positionOf, useNow } from '../room/useRoom.ts';
import { PageHeader } from '../songs/PageHeader.tsx';
import { TrackRow } from '../songs/TrackRow.tsx';
import { Avatar } from '../ui/Avatar.tsx';
import { IconButton } from '../ui/Button.tsx';
import { Confirm } from '../ui/Confirm.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { MySongs } from './MySongs.tsx';
import styles from './QueuePage.module.css';

export function QueuePage() {
  const { mine } = useCurrentRoom();
  const [onlyMine, setOnlyMine] = useState(false);
  return (
    <section aria-label="Queue">
      <PageHeader title="Queue">{onlyMine && mine.length > 0 && <MyActions />}</PageHeader>
      <div className={styles.views}>
        <button type="button" aria-pressed={!onlyMine} onClick={() => setOnlyMine(false)}>
          Up next
        </button>
        <button type="button" aria-pressed={onlyMine} onClick={() => setOnlyMine(true)}>
          My songs {mine.length > 0 && <small>{mine.length}</small>}
        </button>
      </div>
      {onlyMine ? <MySongs /> : <UpNext />}
    </section>
  );
}

function MyActions() {
  const { actions, mine } = useCurrentRoom();
  const attempt = useAttempt();
  const notify = useNotice();
  const [asking, setAsking] = useState(false);
  return (
    <>
      <IconButton
        label="Shuffle your songs"
        disabled={mine.length < 2}
        onClick={() =>
          attempt(async () => {
            await actions.shuffle();
            notify('Your songs are shuffled');
          })
        }
      >
        <IconArrowsShuffle size={24} />
      </IconButton>
      <IconButton label="Remove all your songs" onClick={() => setAsking(true)}>
        <IconTrash size={24} />
      </IconButton>
      {asking && (
        <Confirm
          title="Remove all your songs?"
          action={`Remove ${countSongs(mine.length)}`}
          onConfirm={() => attempt(actions.clear)}
          onClose={() => setAsking(false)}
        >
          The songs of the others stay.
        </Confirm>
      )}
    </>
  );
}

/** What everyone is going to hear, with the songs of all people in turn. */
function UpNext() {
  const { room, upcoming, people } = useCurrentRoom();
  const now = useNow(room.playing, 15_000);
  if (upcoming.length === 0) {
    return (
      <p className={styles.empty}>
        Nothing is waiting. Add songs from the search or your library, or queue them in your Spotify app.
      </p>
    );
  }
  let wait = (room.queue[0]?.durationMs ?? 0) - positionOf(room, now);
  return (
    <ol aria-label="Up next">
      {upcoming.map((item) => {
        const start = wait;
        wait += item.durationMs;
        const adder = people.find(({ id }) => id === item.addedBy);
        return (
          <li key={item.itemId} className={styles.item}>
            <TrackRow
              track={item}
              start={(actions, signal) => actions.playItem(item.itemId, signal)}
              note={<FromSpotify item={item} />}
            >
              <span className={styles.wait}>{formatWait(start)}</span>
              {adder && (
                <span role="img" aria-label={`Added by ${adder.name}`} title={`Added by ${adder.name}`}>
                  <Avatar person={adder} ink={adder.ink} size={28} />
                </span>
              )}
            </TrackRow>
          </li>
        );
      })}
    </ol>
  );
}

export function FromSpotify({ item }: { item: QueueItem }) {
  if (!item.fromSpotify) return null;
  return (
    <span role="img" aria-label="Queued in Spotify" title="Queued in Spotify" className={styles.fromSpotify}>
      <IconBrandSpotify size={16} />
    </span>
  );
}
