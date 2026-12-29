import { useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useState } from 'react';
import { useNavigate } from 'react-router';
import { api, type Me } from '../api.ts';
import { Button } from '../ui/Button.tsx';
import { useAttempt } from '../ui/notice.tsx';
import { Page } from '../ui/Page.tsx';
import { meKey } from '../useMe.ts';
import styles from './Home.module.css';

/** People paste the whole link as often as the code. */
export const codeFrom = (text: string) => text.trim().split('/').pop()?.split('?')[0]?.toUpperCase() ?? '';

export function Home({ me }: { me: Me }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const attempt = useAttempt();
  const [invitation, setInvitation] = useState('');

  const startRoom = () =>
    attempt(async () => {
      const { code } = await api.createRoom();
      await queryClient.invalidateQueries({ queryKey: meKey });
      navigate(`/r/${code}`);
    });
  const openInvitation = (event: FormEvent) => {
    event.preventDefault();
    if (codeFrom(invitation)) navigate(`/r/${codeFrom(invitation)}`);
  };
  const logOut = () =>
    attempt(async () => {
      await api.logout();
      queryClient.setQueryData(meKey, null);
    });

  return (
    <Page>
      <h1>Hi {me.name}</h1>
      {me.room ? (
        <>
          <p>Your room is still open.</p>
          <Button onClick={() => navigate(`/r/${me.room}`)}>Back to the room</Button>
        </>
      ) : (
        <>
          <p>Start a room and send the link to your friends. Everyone in it can add songs.</p>
          <Button onClick={startRoom}>Start a room</Button>
        </>
      )}
      <form className={styles.invitation} onSubmit={openInvitation}>
        <label htmlFor="invitation">Got an invitation?</label>
        <div className={styles.row}>
          <input
            id="invitation"
            placeholder="Link or code"
            autoComplete="off"
            value={invitation}
            onChange={(event) => setInvitation(event.target.value)}
          />
          <Button type="submit" look="quiet" disabled={!codeFrom(invitation)}>
            Open
          </Button>
        </div>
      </form>
      <button type="button" className={styles.logout} onClick={logOut}>
        Log out
      </button>
    </Page>
  );
}
