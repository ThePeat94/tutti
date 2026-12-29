import { IconCheck, IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import type { Track } from '../api.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { IconButton } from '../ui/Button.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { Swipeable } from '../ui/Swipeable.tsx';
import styles from './SongList.module.css';
import { TrackRow } from './TrackRow.tsx';

/** Songs that can be added to the own queue, with a swipe or with a button. */
export function SongList({ tracks, label }: { tracks: Track[]; label: string }) {
  // A playlist can contain a song twice, so the id alone is no key.
  return (
    <ul aria-label={label}>
      {tracks.map((track, index) => (
        <li key={`${index} ${track.id}`} className={styles.song}>
          <Song track={track} />
        </li>
      ))}
    </ul>
  );
}

function Song({ track }: { track: Track }) {
  const { room, actions, mine } = useCurrentRoom();
  const attempt = useAttempt();
  const notify = useNotice();
  const [busy, setBusy] = useState(false);
  const queued = mine.find((item) => item.id === track.id);

  const change = async (action: () => Promise<unknown>, message: string) => {
    if (busy) return;
    setBusy(true);
    if (await attempt(action)) notify(message);
    setBusy(false);
  };
  const add = () => change(() => actions.addTrack(track.id), 'Added to your queue');
  return (
    <Swipeable
      onRight={
        queued
          ? {
              label: 'Already in your queue',
              icon: <IconCheck size={22} />,
              run: () => notify('This song is already in your queue'),
            }
          : { label: 'Add to your queue', icon: <IconPlus size={22} />, run: add }
      }
    >
      <TrackRow track={track} current={track.id === room.queue[0]?.id}>
        {queued ? (
          <IconButton
            label={`Take ${track.title} out of your queue`}
            disabled={busy}
            onClick={() => change(() => actions.remove(queued.itemId), 'Removed from your queue')}
          >
            <span className={styles.queued}>
              <IconCheck size={16} stroke={3} />
            </span>
          </IconButton>
        ) : (
          <IconButton label={`Add ${track.title}`} disabled={busy} onClick={add}>
            <IconPlus size={24} />
          </IconButton>
        )}
      </TrackRow>
    </Swipeable>
  );
}
