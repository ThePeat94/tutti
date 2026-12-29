import { IconHeartFilled, IconMusic } from '@tabler/icons-react';
import { useQuery } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { api, likedSongs } from '../api.ts';
import { countSongs } from '../room/format.ts';
import { useCurrentRoom } from '../room/RoomContext.ts';
import styles from './Library.module.css';
import { PageHeader } from './PageHeader.tsx';

export const usePlaylists = () =>
  useQuery({
    queryKey: ['playlists'],
    queryFn: api.playlists,
    staleTime: 60_000,
    refetchOnWindowFocus: true, // someone may come back from Spotify with a new one
  });

export function Library() {
  const { data: playlists, error } = usePlaylists();
  return (
    <section aria-label="Library">
      <PageHeader title="Library" />
      {error && <p className={styles.message}>{error.message}</p>}
      <ul className={styles.playlists}>
        <Tile id={likedSongs} name="Liked songs" note="Saved in Spotify">
          <IconHeartFilled size={44} />
        </Tile>
        {playlists?.map(({ id, name, tracks, imageUrl }) => (
          <Tile key={id} id={id} name={name} note={countSongs(tracks)}>
            {imageUrl ? (
              <img src={imageUrl} alt="" width={300} height={300} loading="lazy" />
            ) : (
              <IconMusic size={44} />
            )}
          </Tile>
        ))}
      </ul>
    </section>
  );
}

function Tile({ id, name, note, children }: { id: string; name: string; note: string; children: ReactNode }) {
  const { linkTo } = useCurrentRoom();
  return (
    <li>
      <Link to={linkTo(`library/${id}`)} className={styles.tile}>
        <span className={`${styles.cover} ${id === likedSongs ? styles.liked : ''}`}>{children}</span>
        <strong>{name}</strong>
        <span className={styles.note}>{note}</span>
      </Link>
    </li>
  );
}
