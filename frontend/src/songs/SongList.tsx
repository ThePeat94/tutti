import { IconCheck, IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import type { Track } from '../api.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import type { Start } from '../room/usePlay.ts';
import { IconButton } from '../ui/Button.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { Swipeable } from '../ui/Swipeable.tsx';
import styles from './SongList.module.css';
import { TrackRow } from './TrackRow.tsx';

type Props = {
  tracks: Track[];
  label: string;
  /** Some songs do not start alone, but with the rest of their playlist. */
  startAt?: (track: Track, index: number) => Start;
};

const alone =
  ({ id }: Track): Start =>
  (actions, signal) =>
    actions.playTrack(id, signal);

/** Songs that play with a touch, and join the own queue with a swipe or a button. */
export function SongList({ tracks, label, startAt = alone }: Props) {
  // A playlist can contain a song twice, so the id alone is no key.
  return (
    <ul aria-label={label}>
      {tracks.map((track, index) => (
        <li key={`${index} ${track.id}`} className={styles.song}>
          <Song track={track} start={startAt(track, index)} />
        </li>
      ))}
    </ul>
  );
}

function Song({ track, start }: { track: Track; start: Start }) {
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
      <TrackRow track={track} start={start} current={track.id === room.queue[0]?.id}>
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
