import { Route, Routes } from 'react-router';
import { Home } from './home/Home.tsx';
import { Welcome } from './home/Welcome.tsx';
import { RoomEntrance } from './room/RoomEntrance.tsx';
import { Button } from './ui/Button.tsx';
import { Page } from './ui/Page.tsx';
import { useMe } from './useMe.ts';

export function App() {
  const { data: me, error, refetch } = useMe();

  if (error && me === undefined) {
    return (
      <Page>
        <h1>The server does not answer</h1>
        <p>{error.message}</p>
        <Button onClick={() => refetch()}>Try again</Button>
      </Page>
    );
  }
  if (me === undefined) return null;
  return (
    <Routes>
      <Route path="/r/:code/*" element={me ? <RoomEntrance me={me} /> : <Welcome invited />} />
      <Route path="*" element={me ? <Home me={me} /> : <Welcome />} />
    </Routes>
  );
}
