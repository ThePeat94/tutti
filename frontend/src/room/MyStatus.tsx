import { useQuery } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { api, type Listener, loginUrl, type RoomApi } from '../api.ts';
import { Button, ButtonLink } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import styles from './MyStatus.module.css';

/** Says what to do when my own Spotify app does not follow the room. */
export function MyStatus({ me, code, actions }: { me: Listener; code: string; actions: RoomApi }) {
  const attempt = useAttempt();
  const rejoin = <Button onClick={() => attempt(() => actions.rejoin())}>Rejoin</Button>;

  switch (me.status) {
    case 'no_device':
      return <ChooseDevice actions={actions} />;
    case 'paused':
      return (
        <Hint title="You paused the music" action={rejoin}>
          The others are still listening. Press play in Spotify or rejoin here.
        </Hint>
      );
    case 'elsewhere':
      return (
        <Hint title="You are listening to something else" action={rejoin}>
          Rejoin to hear what the room is playing.
        </Hint>
      );
    case 'login_expired':
      return (
        <Hint
          title="Your Spotify login has expired"
          action={<ButtonLink href={loginUrl(`/r/${code}`)}>Log in again</ButtonLink>}
        >
          Spotify asks for a new login every six months.
        </Hint>
      );
    case 'not_allowed':
      return (
        <Hint title="Spotify does not let you in yet" action={rejoin}>
          The owner of this server has to add your account to the allowlist of the Spotify app.
        </Hint>
      );
    case 'no_premium':
      return (
        <Hint title="You need Spotify Premium" action={rejoin}>
          Without it, Spotify does not allow other apps to start songs.
        </Hint>
      );
    case 'unreachable':
      return <Hint title="Spotify does not answer">Your music goes on. Tutti tries again in a moment.</Hint>;
    default:
      return null;
  }
}

function ChooseDevice({ actions }: { actions: RoomApi }) {
  const attempt = useAttempt();
  const { data: devices = [] } = useQuery({
    queryKey: ['devices'],
    queryFn: api.devices,
    refetchInterval: 10_000,
    staleTime: 0,
  });
  return (
    <Hint
      title={devices.length > 0 ? 'Where do you want to listen?' : 'Open Spotify to listen'}
      action={devices.map((device) => (
        <Button key={device.id} onClick={() => attempt(() => actions.rejoin(device.id))}>
          {device.name}
        </Button>
      ))}
    >
      {devices.length > 0
        ? 'These devices have Spotify open.'
        : 'Start the app on your phone or computer. It shows up here within a few seconds.'}
    </Hint>
  );
}

function Hint({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className={styles.hint} aria-live="polite">
      <h2>{title}</h2>
      <p>{children}</p>
      {action && <div className={styles.actions}>{action}</div>}
    </section>
  );
}
