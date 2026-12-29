import { IconArrowsShuffle, IconPlayerSkipForwardFilled } from '@tabler/icons-react';
import { useState } from 'react';
import { Link } from 'react-router';
import { Avatar } from '../ui/Avatar.tsx';
import button from '../ui/Button.module.css';
import { IconButton } from '../ui/Button.tsx';
import { Cover } from '../ui/Cover.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { formatTime } from './format.ts';
import styles from './NowPlaying.module.css';
import { PlayButton } from './PlayButton.tsx';
import { useCurrentRoom } from './RoomContext.ts';
import { positionOf, useNow } from './useRoom.ts';

export function NowPlaying() {
  const { room, actions, people, mine, linkTo } = useCurrentRoom();
  const attempt = useAttempt();
  const notify = useNotice();
  const song = room.queue[0];
  if (!song) {
    return (
      <section className={styles.empty}>
        <h1>What do you want to hear?</h1>
        <p>Add songs, then press play. It starts for everyone, and you take turns.</p>
        <div className={styles.choices}>
          <Link className={`${button.button} ${button.primary}`} to={linkTo('search')}>
            Search for songs
          </Link>
          <Link className={`${button.button} ${button.quiet}`} to={linkTo('library')}>
            Open your playlists
          </Link>
        </div>
      </section>
    );
  }
  const adder = people.find(({ id }) => id === song.addedBy);
  const shuffle = () =>
    attempt(async () => {
      await actions.shuffle();
      notify('Your songs are shuffled');
    });
  return (
    <section className={styles.nowPlaying} aria-label="Now playing">
      <Cover
        key={`cover ${song.itemId}`}
        className={styles.cover}
        url={song.coverUrl || song.imageUrl}
        size={640}
      />
      <div className={styles.title}>
        <div>
          <h1>
            <a href={`https://open.spotify.com/track/${song.id}`} target="_blank" rel="noreferrer">
              {song.title}
            </a>
          </h1>
          <p>{song.artists}</p>
        </div>
        {adder && (
          <span role="img" aria-label={`Added by ${adder.name}`} title={`Added by ${adder.name}`}>
            <Avatar person={adder} ink={adder.ink} size={36} />
          </span>
        )}
      </div>
      <Progress key={`progress ${song.itemId}`} />
      <div className={styles.controls}>
        <IconButton label="Shuffle your songs" disabled={mine.length < 2} onClick={shuffle}>
          <IconArrowsShuffle size={26} />
        </IconButton>
        <PlayButton />
        <IconButton label="Skip for everyone" onClick={() => attempt(() => actions.skip(song.itemId))}>
          <IconPlayerSkipForwardFilled size={28} />
        </IconButton>
      </div>
    </section>
  );
}

function Progress() {
  const { room, actions } = useCurrentRoom();
  const attempt = useAttempt();
  const now = useNow(room.playing);
  const [target, setTarget] = useState<number | null>(null);
  const song = room.queue[0];
  if (!song) return null;

  const position = target ?? positionOf(room, now);
  // Only the final position counts. Every step on the way would interrupt everyone's music.
  const commit = async () => {
    if (target === null) return;
    await attempt(() => actions.seek(song.itemId, target));
    setTarget(null);
  };
  return (
    <div className={styles.progress}>
      <input
        type="range"
        aria-label="Position in the song"
        aria-valuetext={formatTime(position)}
        min={0}
        max={song.durationMs}
        step={1000}
        value={position}
        style={{ '--played': `${(position / song.durationMs) * 100}%` } as React.CSSProperties}
        onChange={(event) => setTarget(event.target.valueAsNumber)}
        onPointerUp={commit}
        onPointerCancel={() => setTarget(null)}
        onKeyUp={commit}
        onBlur={commit}
      />
      <span>{formatTime(position)}</span>
      <span>{formatTime(song.durationMs)}</span>
    </div>
  );
}
