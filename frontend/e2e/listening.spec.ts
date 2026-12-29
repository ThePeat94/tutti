import type { Page } from '@playwright/test';
import { expect, inSpotify, test } from './people.ts';

const nowPlaying = (page: Page) => page.getByRole('region', { name: 'Now playing' }).getByRole('heading');
const listener = (page: Page, name: string) =>
  page
    .getByRole('region', { name: /people|listening|Only you/ })
    .getByRole('listitem')
    .filter({ hasText: name });
const together = /In sync|\d\.\d s (behind|ahead)/;

async function addSong(page: Page, title: string) {
  await page.getByRole('searchbox').fill(title);
  await page.getByRole('button', { name: `Add ${title}` }).click();
  await expect(page.getByRole('button', { name: `Added ${title}` })).toBeVisible();
  await page.getByRole('button', { name: 'Clear search' }).click();
}

test('two people listen to the same queue', async ({ visit }) => {
  const ada = await visit('ada');
  await ada.getByRole('button', { name: 'Start a room' }).click();
  await expect(ada).toHaveURL(/\/r\/\w+/);
  await addSong(ada, 'Copper Sky');

  const ben = await visit('ben', new URL(ada.url()).pathname);
  await ben.getByRole('button', { name: 'Join the room' }).click();
  await addSong(ben, 'Harbour Lights');
  await expect(ada.getByRole('region', { name: 'Up next' })).toContainText('Harbour Lights');

  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  for (const page of [ada, ben]) {
    await expect(nowPlaying(page)).toHaveText('Copper Sky');
    await expect(listener(page, 'Ada')).toContainText(together, { timeout: 10_000 });
    await expect(listener(page, 'Ben')).toContainText(together, { timeout: 10_000 });
  }

  await ben.getByRole('button', { name: 'Skip for everyone' }).click();
  await expect(nowPlaying(ada)).toHaveText('Harbour Lights');
  await expect(nowPlaying(ben)).toHaveText('Harbour Lights');
});

test('everyone takes turns with their own songs', async ({ visit }) => {
  const ada = await visit('ada');
  await ada.getByRole('button', { name: 'Start a room' }).click();
  await expect(ada).toHaveURL(/\/r\/\w+/);
  await addSong(ada, 'Copper Sky');
  await addSong(ada, 'Intermission');
  await addSong(ada, 'Night Bus Home');
  const ben = await visit('ben', new URL(ada.url()).pathname);
  await ben.getByRole('button', { name: 'Join the room' }).click();
  await addSong(ben, 'Harbour Lights');

  const upNext = ben.getByRole('region', { name: 'Up next' });
  await expect(upNext.getByRole('listitem')).toContainText([
    'Harbour Lights',
    'Intermission',
    'Night Bus Home',
  ]);
  await upNext.getByRole('button', { name: 'Only mine' }).click();
  await expect(upNext.getByRole('listitem')).toHaveCount(1);

  await ada.getByRole('button', { name: 'Move Night Bus Home to the top of your songs' }).click();
  await upNext.getByRole('button', { name: 'Only mine' }).click();
  await expect(upNext.getByRole('listitem')).toContainText([
    'Harbour Lights',
    'Night Bus Home',
    'Intermission',
  ]);
});

test('someone whose app was closed gets back in', async ({ visit }) => {
  const ada = await visit('ada');
  await ada.getByRole('button', { name: 'Start a room' }).click();
  await ada.getByRole('button', { name: 'Playlists' }).click();
  await ada.getByRole('button', { name: /Friday kitchen/ }).click();
  await expect(ada.getByText('Added 8 songs from Friday kitchen')).toBeVisible();
  await inSpotify('ada', 'close');

  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  await expect(ada.getByRole('heading', { name: 'Open Spotify to listen' })).toBeVisible();
  await inSpotify('ada', 'open');
  await expect(listener(ada, 'Ada')).toContainText(together, { timeout: 25_000 });
});

test('the next song starts without anyone touching the app', async ({ visit }) => {
  const ada = await visit('ada');
  await ada.getByRole('button', { name: 'Start a room' }).click();
  await addSong(ada, 'Intermission');
  await addSong(ada, 'Night Bus Home');
  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  await expect(nowPlaying(ada)).toHaveText('Night Bus Home', { timeout: 20_000 });
  await expect(listener(ada, 'Ada')).toContainText(together, { timeout: 10_000 });
});

test('leaving goes back to the start', async ({ visit }) => {
  const ada = await visit('ada');
  await ada.getByRole('button', { name: 'Start a room' }).click();
  await ada.getByRole('button', { name: 'Leave the room' }).click();
  await expect(ada.getByRole('button', { name: 'Start a room' })).toBeVisible();
});
