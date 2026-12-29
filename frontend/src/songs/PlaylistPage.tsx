import { IconChevronLeft, IconHeartFilled, IconPlaylistAdd } from '@tabler/icons-react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router';
import { api, likedSongs } from '../api.ts';
import { countSongs } from '../room/format.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { Button } from '../ui/Button.tsx';
import { Cover } from '../ui/Cover.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { usePlaylists } from './Library.tsx';
import styles from './PlaylistPage.module.css';
import { PlayPlaylist } from './PlayPlaylist.tsx';
import { ShuffleSwitch } from './ShuffleSwitch.tsx';
import { SongList } from './SongList.tsx';
import { useShuffle } from './useShuffle.ts';

export function PlaylistPage() {
  const { playlistId = '' } = useParams();
  const { linkTo } = useCurrentRoom();
  const playlist = usePlaylists().data?.find(({ id }) => id === playlistId);
  const { data, error, hasNextPage, isFetching, fetchNextPage } = useInfiniteQuery({
    queryKey: ['playlist', playlistId],
    queryFn: ({ pageParam }) => api.playlistPage(playlistId, pageParam),
    initialPageParam: 0,
    getNextPageParam: ({ next }) => next || undefined,
  });
  const name = playlistId === likedSongs ? 'Liked songs' : (playlist?.name ?? 'Playlist');
  const total = data?.pages[0]?.total;
  const songs =
    data?.pages.flatMap(({ tracks }, page) =>
      tracks.map((track) => ({ track, offset: Number(data.pageParams[page]) })),
    ) ?? [];
  const [shuffle] = useShuffle();

  return (
    <section aria-label={name}>
      <Link to={linkTo('library')} className={styles.back}>
        <IconChevronLeft size={24} aria-hidden="true" />
        Library
      </Link>
      <header className={styles.header}>
        {playlistId === likedSongs ? (
          <span className={`${styles.cover} ${styles.liked}`}>
            <IconHeartFilled size={48} />
          </span>
        ) : (
          <Cover className={styles.cover} url={playlist?.imageUrl ?? ''} size={300} />
        )}
        <div>
          <h1>{name}</h1>
          {total !== undefined && <p>{countSongs(total)}</p>}
        </div>
      </header>
      {total ? (
        <div className={styles.actions}>
          <AddAll id={playlistId} name={name} total={total} />
          <ShuffleSwitch />
          <PlayPlaylist id={playlistId} name={name} large />
        </div>
      ) : null}
      {total === 0 && <p className={styles.message}>This playlist has no songs.</p>}
      <SongList
        tracks={songs.map(({ track }) => track)}
        label="Songs"
        startAt={(track, index) => (actions, signal) => {
          const order = { shuffle, startId: track.id, offset: songs[index]?.offset };
          return actions.playPlaylist(playlistId, order, signal);
        }}
      />
      {error && <p className={styles.message}>{error.message}</p>}
      {error && data && (
        <Button look="quiet" onClick={() => fetchNextPage()}>
          Load the other songs
        </Button>
      )}
      {hasNextPage && !isFetching && !error && <LoadMore onReach={fetchNextPage} />}
    </section>
  );
}

/** Adds the songs without an interruption for the others. */
function AddAll({ id, name, total }: { id: string; name: string; total: number }) {
  const { actions } = useCurrentRoom();
  const [shuffle] = useShuffle();
  const attempt = useAttempt();
  const notify = useNotice();
  const [busy, setBusy] = useState(false);
  const add = async () => {
    setBusy(true);
    await attempt(async () => {
      const { added } = await actions.addPlaylist(id, shuffle);
      notify(`Added ${added < total ? `${added} of ${countSongs(total)}` : countSongs(added)} from ${name}`);
    });
    setBusy(false);
  };
  return (
    <Button look="quiet" disabled={busy} onClick={add}>
      <IconPlaylistAdd size={22} aria-hidden="true" />
      Add to queue
    </Button>
  );
}

/** Loads the next songs shortly before the end of the list is on the screen. */
function LoadMore({ onReach }: { onReach: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!end.current) return;
    const observer = new IntersectionObserver(([entry]) => entry?.isIntersecting && onReach(), {
      rootMargin: '800px',
    });
    observer.observe(end.current);
    return () => observer.disconnect();
  }, [onReach]);
  return <div ref={end} />;
}
