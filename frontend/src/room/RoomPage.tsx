import { IconDoorExit, IconLink } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo } from 'react';
import { useNavigate } from 'react-router';
import { type Me, roomApi } from '../api.ts';
import { Button, IconButton } from '../ui/Button.tsx';
import { useAttempt, useNotice } from '../ui/notice.tsx';
import { meKey } from '../useMe.ts';
import { AddSongs } from './AddSongs.tsx';
import { Listeners } from './Listeners.tsx';
import { MyStatus } from './MyStatus.tsx';
import { NowPlaying } from './NowPlaying.tsx';
import { Queue } from './Queue.tsx';
import styles from './RoomPage.module.css';
import { useRoom } from './useRoom.ts';

export function RoomPage({ me, code }: { me: Me; code: string }) {
  const { room, connected } = useRoom(code);
  const actions = useMemo(() => roomApi(code), [code]);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const attempt = useAttempt();
  const notify = useNotice();

  const song = room?.queue[0];
  useEffect(() => {
    document.title = song && room?.playing ? `${song.title} – Tutti` : 'Tutti';
    return () => {
      document.title = 'Tutti';
    };
  }, [song, room?.playing]);

  const invite = async () => {
    const url = `${location.origin}/r/${code}`;
    if (navigator.share && matchMedia('(pointer: coarse)').matches) {
      await navigator.share({ title: 'Listen with me on Tutti', url }).catch(() => {});
      return;
    }
    await navigator.clipboard.writeText(url).then(
      () => notify('Link copied. Send it to your friends.'),
      () => notify(url),
    );
  };
  const leave = () =>
    attempt(async () => {
      await actions.leave();
      await queryClient.invalidateQueries({ queryKey: meKey });
      navigate('/');
    });

  if (!room) return null;
  const myself = room.listeners.find((listener) => listener.id === me.id);
  return (
    <div className={styles.room}>
      <header className={styles.header}>
        <span className={styles.wordmark}>Tutti</span>
        <Button look="quiet" onClick={invite}>
          <IconLink size={20} aria-hidden="true" />
          Invite
        </Button>
        <IconButton label="Leave the room" onClick={leave}>
          <IconDoorExit size={24} />
        </IconButton>
      </header>
      {!connected && (
        <p role="status" className={styles.offline}>
          Connection lost. Your music goes on, and this page reconnects by itself.
        </p>
      )}
      <main className={styles.columns}>
        <div className={styles.stage}>
          {myself && <MyStatus me={myself} code={code} actions={actions} />}
          <NowPlaying room={room} actions={actions} />
        </div>
        <div className={styles.side}>
          <Listeners listeners={room.listeners} myId={me.id} />
          <AddSongs actions={actions} />
          <Queue upcoming={room.queue.slice(1)} listeners={room.listeners} myId={me.id} actions={actions} />
        </div>
      </main>
    </div>
  );
}
