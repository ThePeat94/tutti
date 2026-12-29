import { useQuery } from '@tanstack/react-query';
import type { ReactNode } from 'react';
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

/** After ten minutes, the devices are only checked when someone returns to the page. */
const maxChecks = 60;

function ChooseDevice() {
  const { actions } = useCurrentRoom();
  const attempt = useAttempt();
  const { data: devices = [] } = useQuery({
    queryKey: ['devices'],
    queryFn: api.devices,
    refetchInterval: ({ state }) => state.dataUpdateCount < maxChecks && 10_000,
    refetchOnWindowFocus: true,
    staleTime: 0,
  });
  return (
    <Hint
      title={devices.length > 0 ? 'Where do you want to listen?' : awayTitles.no_device}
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
