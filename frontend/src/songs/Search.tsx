import { IconSearch, IconX } from '@tabler/icons-react';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, likedSongs } from '../api.ts';
import { PageHeader } from './PageHeader.tsx';
import styles from './Search.module.css';
import { SongList } from './SongList.tsx';

/** Still there after a look into the queue. */
let lastText = '';

export function Search() {
  const [text, setText] = useState(lastText);
  const searchText = useDebounced(text.trim(), 350);
  useEffect(() => {
    lastText = text;
  }, [text]);
  const { data: results, error } = useQuery({
    queryKey: ['search', searchText],
    queryFn: () => api.search(searchText),
    enabled: searchText.length > 1,
    placeholderData: (previous) => previous,
  });
  const searching = text.trim().length > 1;

  return (
    <section aria-label="Search">
      <PageHeader title="Search" />
      <div className={styles.bar}>
        <label className={styles.search}>
          <IconSearch size={22} aria-hidden="true" />
          <input
            type="search"
            aria-label="Search for songs"
            placeholder="Title, artist or song link"
            enterKeyHint="search"
            autoComplete="off"
            autoCorrect="off"
            value={text}
            onChange={(event) => setText(event.target.value)}
            onKeyDown={(event) => event.key === 'Enter' && event.currentTarget.blur()}
          />
          {text && (
            <button type="button" aria-label="Clear search" onClick={() => setText('')}>
              <IconX size={20} />
            </button>
          )}
        </label>
      </div>
      {!searching && <Suggestions />}
      {searching && error && <p className={styles.message}>{error.message}</p>}
      {searching && !error && results?.length === 0 && (
        <p className={styles.message}>No song found. Try the title together with the artist.</p>
      )}
      {searching && !error && results && results.length > 0 && (
        <SongList tracks={results} label="Search results" />
      )}
    </section>
  );
}

/** Something to swipe before anyone has typed a word. */
function Suggestions() {
  const { data } = useQuery({
    queryKey: ['suggestions'],
    queryFn: () => api.playlistPage(likedSongs, 0),
    staleTime: Number.POSITIVE_INFINITY,
  });
  return (
    <>
      <p className={styles.message}>
        Swipe a song to the right to add it to your queue. Songs that you queue in your Spotify app come here
        on their own.
      </p>
      {data && data.tracks.length > 0 && (
        <>
          <h2 className={styles.heading}>From your liked songs</h2>
          <SongList tracks={data.tracks.slice(0, 20)} label="From your liked songs" />
        </>
      )}
    </>
  );
}

function useDebounced(value: string, delay: number) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}
