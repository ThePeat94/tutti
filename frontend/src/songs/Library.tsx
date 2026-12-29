import { IconHeartFilled } from '@tabler/icons-react';
import { useQuery } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { api, likedSongs } from '../api.ts';
import { countSongs } from '../room/format.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import { Cover } from '../ui/Cover.tsx';
import styles from './Library.module.css';
import { PageHeader } from './PageHeader.tsx';
import { PlayPlaylist } from './PlayPlaylist.tsx';
import { ShuffleSwitch } from './ShuffleSwitch.tsx';

export const usePlaylists = () =>
  useQuery({
    queryKey: ['playlists'],
    queryFn: api.playlists,
    staleTime: 60_000,
    refetchOnWindowFocus: true, // someone may come back from Spotify with a new one
  });

export function Library() {
  return (
    <section aria-label="Library">
      <PageHeader title="Library">
        <ShuffleSwitch />
      </PageHeader>
      <Playlists />
    </section>
  );
}

/** The own playlists, each with a button that starts it. */
export function Playlists({ limit = Number.POSITIVE_INFINITY }: { limit?: number }) {
  const { data: playlists, error } = usePlaylists();
  return (
    <>
      {error && <p className={styles.message}>{error.message}</p>}
      <ul className={styles.playlists}>
        <Tile id={likedSongs} name="Liked songs" note="Saved in Spotify">
          <IconHeartFilled size={44} />
        </Tile>
        {playlists?.slice(0, limit - 1).map(({ id, name, tracks, imageUrl }) => (
          <Tile key={id} id={id} name={name} note={countSongs(tracks)}>
            <Cover url={imageUrl} size={300} lazy />
          </Tile>
        ))}
      </ul>
    </>
  );
}

function Tile({ id, name, note, children }: { id: string; name: string; note: string; children: ReactNode }) {
  const { linkTo } = useCurrentRoom();
  return (
    <li className={styles.tile}>
      <Link to={linkTo(`library/${id}`)}>
        <span className={`${styles.cover} ${id === likedSongs ? styles.liked : ''}`}>{children}</span>
        <strong>{name}</strong>
        <span className={styles.note}>{note}</span>
      </Link>
      <PlayPlaylist id={id} name={name} />
    </li>
  );
}
