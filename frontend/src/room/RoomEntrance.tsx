import { useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router';
import { api, type Me } from '../api.ts';
import { Button } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { Page } from '../ui/Page.tsx';
import { meKey } from '../useMe.ts';
import { RoomPage } from './RoomPage.tsx';

/** Asks before joining, because that starts music on someone's phone. */
export function RoomEntrance({ me }: { me: Me }) {
  const { code = '' } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const attempt = useAttempt();

  if (me.room === code) return <RoomPage me={me} code={code} />;

  const join = () =>
    attempt(async () => {
      await api.join(code);
      await queryClient.invalidateQueries({ queryKey: meKey });
    });
  return (
    <Page>
      <h1>Ready to listen?</h1>
      <p>
        Open Spotify on the device you want to hear the music on. When you join, it plays what the others are
        hearing.
        {me.room && ' You will leave the room you are in now.'}
      </p>
      <Button onClick={join}>Join the room</Button>
      <Button look="quiet" onClick={() => navigate('/')}>
        Not now
      </Button>
    </Page>
  );
}
