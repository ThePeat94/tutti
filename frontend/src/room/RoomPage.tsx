import { IconDoorExit } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { Navigate, Route, Routes, useNavigate, useParams } from 'react-router';
import { type Me, roomApi } from '../api.ts';
import { QueuePage } from '../queue/QueuePage.tsx';
import { Library } from '../songs/Library.tsx';
import { PlaylistPage } from '../songs/PlaylistPage.tsx';
import { Search } from '../songs/Search.tsx';
import { useTint } from '../tint/useTint.ts';
import { IconButton } from '../ui/Button.tsx';
import { Confirm } from '../ui/Confirm.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { useWide } from '../ui/useWide.ts';
import { meKey } from '../useMe.ts';
import { countSongs } from './format.ts';
import { Listeners } from './Listeners.tsx';
import { MiniPlayer } from './MiniPlayer.tsx';
import { MyStatus } from './MyStatus.tsx';
import { NowPlaying } from './NowPlaying.tsx';
import { RoomContext, useCurrentRoom, useRoomValue } from './RoomContext.ts';
import styles from './RoomPage.module.css';
import { Tabs } from './Tabs.tsx';
import { type LiveRoom, useRoom } from './useRoom.ts';

export function RoomPage({ me, code }: { me: Me; code: string }) {
  const { room, connected } = useRoom(code);
  if (!room) return null;
  return <OpenRoom room={room} me={me} connected={connected} />;
}

function OpenRoom({ room, me, connected }: { room: LiveRoom; me: Me; connected: boolean }) {
  const actions = useMemo(() => roomApi(room.code), [room.code]);
  const value = useRoomValue(room, me, actions);
  const wide = useWide();
  const page = useParams()['*'];
  const song = room.queue[0];
  useTint(song?.imageUrl);
  useEffect(() => {
    document.title = song && room.playing ? `${song.title} – Tutti` : 'Tutti';
    return () => {
      document.title = 'Tutti';
    };
  }, [song, room.playing]);
  // A new page starts at its top, like in an app.
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [page]);

  const pages = (
    <Routes>
      <Route path="search" element={<Search />} />
      <Route path="library" element={<Library />} />
      <Route path="library/:playlistId" element={<PlaylistPage />} />
      <Route path="queue" element={<QueuePage />} />
      <Route
        path="*"
        element={wide ? <Navigate to={value.linkTo(song ? 'queue' : 'library')} replace /> : <Stage />}
      />
    </Routes>
  );
  return (
    <RoomContext value={value}>
      <div className={styles.room}>
        {!connected && (
          <p role="status" className={styles.offline}>
            Connection lost. Your music goes on, and this page reconnects by itself.
          </p>
        )}
        {wide ? (
          <div className={styles.columns}>
            <Stage />
            <main>
              <Tabs withRoom={false} />
              {pages}
            </main>
          </div>
        ) : (
          <>
            <main>{pages}</main>
            <div className={styles.dock} data-dock={page && song ? 'player' : 'tabs'}>
              {page && <MiniPlayer />}
              <Tabs withRoom />
            </div>
          </>
        )}
      </div>
    </RoomContext>
  );
}

function Stage() {
  return (
    <div className={styles.stage}>
      <header className={styles.header}>
        <span className={styles.wordmark}>Tutti</span>
        <LeaveButton />
      </header>
      <MyStatus />
      <NowPlaying />
      <Listeners />
    </div>
  );
}

function LeaveButton() {
  const { actions, mine, people } = useCurrentRoom();
  const [asking, setAsking] = useState(false);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const attempt = useAttempt();
  const leave = () =>
    attempt(async () => {
      await actions.leave();
      await queryClient.invalidateQueries({ queryKey: meKey });
      navigate('/');
    });
  return (
    <>
      <IconButton label="Leave the room" onClick={() => setAsking(true)}>
        <IconDoorExit size={24} />
      </IconButton>
      {asking && (
        <Confirm title="Leave the room?" action="Leave" onConfirm={leave} onClose={() => setAsking(false)}>
          {people.length > 1 ? 'Your music stops, and the others keep listening.' : 'Your music stops.'}
          {mine.length > 0 && ` ${countSongs(mine.length)} of yours will no longer be played.`}
        </Confirm>
      )}
    </>
  );
}
