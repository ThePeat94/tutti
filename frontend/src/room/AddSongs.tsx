import { IconArrowsShuffle, IconCheck, IconPlaylist, IconPlus, IconSearch, IconX } from '@tabler/icons-react';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, type Playlist, type RoomApi, type Track } from '../api.ts';
import { Button, IconButton } from '../ui/Button.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import styles from './AddSongs.module.css';
import { TrackRow } from './TrackRow.tsx';

export function AddSongs({ actions }: { actions: RoomApi }) {
  const [text, setText] = useState('');
  const searchText = useDebounced(text.trim(), 350);
  const { data: results, error } = useQuery({
    queryKey: ['search', searchText],
    queryFn: () => api.search(searchText),
    enabled: searchText.length > 1,
    placeholderData: (previous) => previous,
  });
  const searching = text.trim().length > 1;

  return (
    <section aria-label="Add songs">
      <div className={styles.bar}>
        <label className={styles.search}>
          <IconSearch size={20} aria-hidden="true" />
          <input
            type="search"
            aria-label="Search for songs"
            placeholder="Search or paste a song link"
            enterKeyHint="search"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          {text && (
            <button type="button" aria-label="Clear search" onClick={() => setText('')}>
              <IconX size={18} />
            </button>
          )}
        </label>
        <Playlists actions={actions} />
      </div>
      {searching && error && <p className={styles.message}>{error.message}</p>}
      {searching && !error && results?.length === 0 && (
        <p className={styles.message}>No song found. Try the title together with the artist.</p>
      )}
      {searching && !error && results && results.length > 0 && (
        <ul className={styles.results} aria-label="Search results">
          {results.map((track) => (
            <TrackRow key={track.id} track={track}>
              <AddButton track={track} actions={actions} />
            </TrackRow>
          ))}
        </ul>
      )}
    </section>
  );
}

function AddButton({ track, actions }: { track: Track; actions: RoomApi }) {
  const attempt = useAttempt();
  const [state, setState] = useState<'idle' | 'busy' | 'added'>('idle');
  const add = async () => {
    setState('busy');
    setState((await attempt(() => actions.addTrack(track.id))) ? 'added' : 'idle');
  };
  return (
    <IconButton
      label={state === 'added' ? `Added ${track.title}` : `Add ${track.title}`}
      disabled={state !== 'idle'}
      onClick={add}
    >
      {state === 'added' ? <IconCheck size={22} /> : <IconPlus size={22} />}
    </IconButton>
  );
}

function Playlists({ actions }: { actions: RoomApi }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, setOpen] = useState(false);
  const [shuffle, setShuffle] = useState(true);
  const attempt = useAttempt();
  const notify = useNotice();
  const { data: playlists, error } = useQuery({
    queryKey: ['playlists'],
    queryFn: api.playlists,
    enabled: open,
  });

  const show = () => {
    setOpen(true);
    dialog.current?.showModal();
  };
  const add = (playlist: Playlist) => {
    dialog.current?.close();
    return attempt(async () => {
      const { added } = await actions.addPlaylist(playlist.id, shuffle);
      const count = added < playlist.tracks ? `${added} of ${playlist.tracks}` : added;
      notify(`Added ${count} ${playlist.tracks === 1 ? 'song' : 'songs'} from ${playlist.name}`);
    });
  };
  return (
    <>
      <Button look="quiet" onClick={show}>
        <IconPlaylist size={20} aria-hidden="true" />
        Playlists
      </Button>
      <dialog ref={dialog} className={styles.dialog} aria-labelledby="playlists">
        <header>
          <h2 id="playlists">Your playlists</h2>
          <IconButton label="Close" onClick={() => dialog.current?.close()}>
            <IconX size={22} />
          </IconButton>
        </header>
        <label className={styles.shuffle}>
          <input type="checkbox" checked={shuffle} onChange={(event) => setShuffle(event.target.checked)} />
          <IconArrowsShuffle size={20} aria-hidden="true" />
          Shuffle the songs
        </label>
        {error && <p>{error.message}</p>}
        {playlists?.length === 0 && <p>You have no playlists in Spotify yet.</p>}
        <ul>
          {playlists?.map((playlist) => (
            <li key={playlist.id}>
              <button type="button" className={styles.playlist} onClick={() => add(playlist)}>
                {playlist.imageUrl && (
                  <img src={playlist.imageUrl} alt="" width={48} height={48} loading="lazy" />
                )}
                <span>
                  <strong>{playlist.name}</strong>
                  <small>{playlist.tracks} songs</small>
                </span>
              </button>
            </li>
          ))}
        </ul>
      </dialog>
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
