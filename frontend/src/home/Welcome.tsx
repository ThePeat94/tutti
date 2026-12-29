import { useLocation, useSearchParams } from 'react-router';
import { loginUrl } from '../api.ts';
import { ButtonLink } from '../ui/Button.tsx';
import { Discs, inkOf } from '../ui/Discs.tsx';
import { Page } from '../ui/Page.tsx';
import styles from './Welcome.module.css';

const problems: Record<string, string> = {
  cancelled: 'You cancelled the login. Tutti needs it to start songs in your Spotify app.',
  not_allowed:
    'Your Spotify account is not on the allowlist of this server. Send its owner the email address of your Spotify account, so that they can add you.',
  failed: 'The login did not work. Try it once more.',
};

export function Welcome({ invited = false }: { invited?: boolean }) {
  const { pathname } = useLocation();
  const problem = problems[useSearchParams()[0].get('login') ?? ''];

  return (
    <Page>
      <div className={styles.discs}>
        <Discs
          arrive
          discs={[
            { id: 'you', ink: inkOf(0), offset: -0.35 },
            { id: 'friend', ink: inkOf(1), offset: 0.35 },
          ]}
        />
      </div>
      {invited ? (
        <h1>You are invited to listen</h1>
      ) : (
        <h1>
          Same song,
          <br /> same second
        </h1>
      )}
      <p>
        Everyone hears the music in their own Spotify app, on a phone or a computer. Tutti keeps you together.
      </p>
      {problem && (
        <p role="alert" className={styles.problem}>
          {problem}
        </p>
      )}
      <ButtonLink href={loginUrl(pathname)}>Log in with Spotify</ButtonLink>
      <p className={styles.small}>You need Spotify Premium. Tutti is not affiliated with Spotify.</p>
    </Page>
  );
}
