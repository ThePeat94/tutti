import { useQuery } from '@tanstack/react-query';
import { type ReactNode, useEffect, useState } from 'react';
import { api, loginUrl } from '../api.ts';
import { Button, ButtonLink } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { awayTitles } from './format.ts';
import styles from './MyStatus.module.css';
import { useCurrentRoom } from './RoomContext.ts';

/** Says what to do when my own Spotify app does not follow the room. */
export function MyStatus() {
  const { room, actions, myself } = useCurrentRoom();
  const attempt = useAttempt();
  const title = myself && awayTitles[myself.status];
  if (!title) return null;
  const rejoin = <Button onClick={() => attempt(() => actions.rejoin())}>Rejoin</Button>;

  switch (myself.status) {
    case 'no_device':
      return <ChooseDevice />;
    case 'paused':
      if (!room.playing) return <Hint title={title}>Press play here or in Spotify to go on.</Hint>;
      return (
        <Hint title={title} action={rejoin}>
          The room plays on. Press play in Spotify or rejoin here.
        </Hint>
      );
    case 'elsewhere':
      return (
        <Hint title={title} action={rejoin}>
          Rejoin to hear what the room is playing.
        </Hint>
      );
    case 'asleep':
      return (
        <Hint title={title} action={rejoin}>
          Tutti has stopped looking at your Spotify app. Rejoin to use it for the room again.
        </Hint>
      );
    case 'unplayable':
      return (
        <Hint title={title}>
          It may be missing in your country. You are back with the others when the next one begins.
        </Hint>
      );
    case 'login_expired':
      return (
        <Hint title={title} action={<ButtonLink href={loginUrl(`/r/${room.code}`)}>Log in again</ButtonLink>}>
          Spotify asks for a new login every six months.
        </Hint>
      );
    case 'not_allowed':
      return (
        <Hint title={title} action={rejoin}>
          The owner of this server has to add your account to the allowlist of the Spotify app.
        </Hint>
      );
    case 'no_premium':
      return (
        <Hint title={title} action={rejoin}>
          Without it, Spotify does not allow other apps to start songs.
        </Hint>
      );
    case 'unreachable':
      return (
        <Hint title={title} action={rejoin}>
          Your music goes on, and Tutti keeps trying to reach it.
        </Hint>
      );
    default:
      return null;
  }
}

/** A page that someone has forgotten should not ask Spotify all night. */
const patience = 10 * 60_000;

function ChooseDevice() {
  const { actions } = useCurrentRoom();
  const attempt = useAttempt();
  const [looking, setLooking] = useState(true);
  useEffect(() => {
    if (!looking) return;
    const timer = setTimeout(() => setLooking(false), patience);
    return () => clearTimeout(timer);
  }, [looking]);
  const { data: devices = [], refetch } = useQuery({
    queryKey: ['devices'],
    queryFn: api.devices,
    refetchInterval: looking && 10_000,
    refetchOnWindowFocus: true,
    staleTime: 0,
  });

  if (devices.length > 0) {
    return (
      <Hint
        title="Where do you want to listen?"
        action={devices.map((device) => (
          <Button key={device.id} onClick={() => attempt(() => actions.rejoin(device.id))}>
            {device.name}
          </Button>
        ))}
      >
        These devices have Spotify open.
      </Hint>
    );
  }
  if (looking) {
    return (
      <Hint title={awayTitles.no_device}>
        Start the app on your phone or computer. It shows up here within a few seconds.
      </Hint>
    );
  }
  const lookAgain = () => {
    setLooking(true);
    refetch();
  };
  return (
    <Hint title={awayTitles.no_device} action={<Button onClick={lookAgain}>Look again</Button>}>
      Start the app on your phone or computer first.
    </Hint>
  );
}

function Hint({
  title,
  action,
  children,
}: {
  title: string | undefined;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className={styles.hint} aria-live="polite" data-hint>
      <h2>{title}</h2>
      <p>{children}</p>
      {action && <div className={styles.actions}>{action}</div>}
    </section>
  );
}
