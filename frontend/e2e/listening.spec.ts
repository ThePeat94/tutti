import type { Page } from '@playwright/test';
import { expect, inSpotify, type Name, test } from './people.ts';

const nowPlaying = (page: Page) => page.getByRole('region', { name: 'Now playing' }).getByRole('heading');
const listener = (page: Page, name: string) =>
  page
    .getByRole('region', { name: /people|listening|Only you/ })
    .getByRole('listitem')
    .filter({ hasText: name });
const upNext = (page: Page) => page.getByRole('list', { name: 'Up next' }).getByRole('listitem');
const mySongs = (page: Page) => page.getByRole('list', { name: 'My songs' }).getByRole('listitem');
const together = /In sync|\d\.\d s (behind|ahead)/;

/** Opens a page of the room. On a computer, the room itself is always there. */
async function open(page: Page, name: 'Room' | 'Queue' | 'Search' | 'Library') {
  const link = page.getByRole('navigation', { name: 'Room' }).getByRole('link', { name });
  await expect(page.getByRole('link', { name: 'Search', exact: true })).toBeVisible();
  if (name !== 'Room' || (await link.isVisible())) await link.click();
}

async function startRoom(page: Page) {
  await page.getByRole('button', { name: 'Start a room' }).click();
  await expect(page).toHaveURL(/\/r\/\w+/);
  return `/r/${page.url().split('/r/')[1]?.slice(0, 10)}`;
}

async function join(visit: (name: Name, path: string) => Promise<Page>, name: Name, path: string) {
  const page = await visit(name, path);
  await page.getByRole('button', { name: 'Join the room' }).click();
  return page;
}

async function addSong(page: Page, title: string) {
  await open(page, 'Search');
  await page.getByRole('searchbox').fill(title);
  const added = page.waitForResponse((response) => response.url().endsWith('/queue') && response.ok());
  await page.getByRole('button', { name: `Add ${title}` }).click();
  await added;
}

/** Moves a finger to the side, which only a real browser turns into pointer events. */
async function swipe(page: Page, title: string, distance: number) {
  const row = page.getByText(title, { exact: true });
  await row.scrollIntoViewIfNeeded();
  const box = await row.boundingBox();
  if (!box) throw new Error(`${title} is not on the screen`);
  const browser = await page.context().newCDPSession(page);
  const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', moved = 0) =>
    browser.send('Input.dispatchTouchEvent', {
      type,
      touchPoints: type === 'touchEnd' ? [] : [{ x: 150 + moved, y: box.y + box.height / 2 }],
    });
  await touch('touchStart');
  for (let step = 1; step <= 8; step++) await touch('touchMove', (distance * step) / 8);
  await touch('touchEnd');
}

test('two people listen to the same queue', async ({ visit }) => {
  const ada = await visit('ada');
  const path = await startRoom(ada);
  await addSong(ada, 'Copper Sky');
  const ben = await join(visit, 'ben', path);
  await addSong(ben, 'Harbour Lights');
  await open(ada, 'Queue');
  await expect(upNext(ada)).toContainText(['Harbour Lights']);

  await open(ada, 'Room');
  await open(ben, 'Room');
  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  for (const [page, me, other] of [
    [ada, 'You', 'Ben'],
    [ben, 'You', 'Ada'],
  ] as const) {
    await expect(nowPlaying(page)).toHaveText('Copper Sky');
    await expect(listener(page, me)).toContainText(together, { timeout: 10_000 });
    await expect(listener(page, other)).toContainText(together, { timeout: 10_000 });
  }

  await ben.getByRole('button', { name: 'Skip for everyone' }).click();
  await expect(nowPlaying(ada)).toHaveText('Harbour Lights');
  await expect(nowPlaying(ben)).toHaveText('Harbour Lights');
});

test('a touch starts a song or a playlist for everyone', async ({ visit }) => {
  const ada = await visit('ada');
  const path = await startRoom(ada);
  const ben = await join(visit, 'ben', path);
  await open(ada, 'Library');
  await ada.getByRole('button', { name: 'Play Friday kitchen' }).click();
  await open(ben, 'Room');
  await expect(nowPlaying(ben)).toHaveText('Night Bus Home');
  await expect(listener(ben, 'You')).toContainText(together, { timeout: 10_000 });

  await open(ben, 'Library');
  await ben.getByRole('link', { name: /Long way home/ }).click();
  await ben.getByRole('button', { name: 'Play Harbour Lights by Velvet Transit' }).click();
  await open(ben, 'Queue');
  await expect(upNext(ben)).toContainText(['Second Balcony', 'Borrowed Umbrella', 'Warm Static']);
  await ben.getByRole('button', { name: /^Play Warm Static/ }).click();
  await open(ada, 'Search');
  await ada.getByRole('searchbox').fill('Copper Sky');
  await ada.getByRole('button', { name: 'Play Copper Sky by Halden' }).click();

  await open(ada, 'Room');
  await expect(nowPlaying(ada)).toHaveText('Copper Sky');
  for (const name of ['You', 'Ben']) {
    await expect(listener(ada, name)).toContainText(together, { timeout: 10_000 });
  }
});

test('the cover changes with the song', async ({ visit }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await open(ada, 'Library');
  await ada.getByRole('button', { name: 'Play Friday kitchen' }).click();
  await open(ada, 'Room');
  const covers = ada.getByRole('region', { name: 'Now playing' }).locator('img');
  for (const title of ['Night Bus Home', 'Second Balcony', 'Warm Static']) {
    await expect(nowPlaying(ada)).toHaveText(title);
    await expect(covers).toHaveCount(1);
    await ada.getByRole('button', { name: 'Skip for everyone' }).click();
  }
});

test('everyone takes turns with their own songs', async ({ visit }) => {
  const ada = await visit('ada');
  const path = await startRoom(ada);
  await addSong(ada, 'Copper Sky');
  await addSong(ada, 'Intermission');
  await addSong(ada, 'Night Bus Home');
  const ben = await join(visit, 'ben', path);
  await addSong(ben, 'Harbour Lights');
  await open(ben, 'Queue');
  await expect(upNext(ben)).toContainText(['Harbour Lights', 'Intermission', 'Night Bus Home']);

  await open(ada, 'Queue');
  await ada.getByRole('button', { name: /My songs/ }).click();
  await expect(mySongs(ada)).toContainText(['Intermission', 'Night Bus Home']);
  const handle = await ada.getByRole('button', { name: /^Move Night Bus Home/ }).boundingBox();
  if (!handle) throw new Error('no handle');
  await ada.mouse.move(handle.x + 20, handle.y + 30);
  await ada.mouse.down();
  await ada.mouse.move(handle.x + 20, handle.y - 10, { steps: 4 });
  await ada.mouse.move(handle.x + 20, handle.y - 30, { steps: 4 });
  await ada.mouse.up();
  await expect(mySongs(ada)).toContainText(['Night Bus Home', 'Intermission']);
  await expect(upNext(ben)).toContainText(['Harbour Lights', 'Night Bus Home', 'Intermission']);
});

test('songs from a playlist can be added one by one', async ({ visit, hasTouch }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await open(ada, 'Library');
  await ada.getByRole('link', { name: /Friday kitchen/ }).click();
  await ada.getByRole('button', { name: 'Add Warm Static' }).click();
  if (hasTouch) await swipe(ada, 'Second Balcony', 180);
  else await ada.getByRole('button', { name: 'Add Second Balcony' }).click();
  await expect(ada.getByRole('button', { name: 'Take Second Balcony out of your queue' })).toBeVisible();
  await ada.getByRole('button', { name: 'Add Copper Sky' }).click();

  await open(ada, 'Queue');
  await ada.getByRole('button', { name: /My songs/ }).click();
  await expect(mySongs(ada)).toContainText(['Second Balcony', 'Copper Sky']);
  if (hasTouch) await swipe(ada, 'Second Balcony', -140);
  else await ada.getByRole('button', { name: 'Remove Second Balcony' }).click();
  await expect(mySongs(ada)).toHaveText([/Copper Sky/]);
});

test('a song that someone queues in Spotify joins their songs', async ({ visit }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await addSong(ada, 'Copper Sky');
  await addSong(ada, 'Harbour Lights');
  await open(ada, 'Room');
  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  await expect(listener(ada, 'You')).toContainText(together, { timeout: 10_000 });

  await inSpotify('ada', 'queue?track=demo14');
  await open(ada, 'Queue');
  await expect(upNext(ada)).toContainText(['Orbit Song', 'Harbour Lights'], { timeout: 10_000 });
  await expect(upNext(ada).first().getByRole('img', { name: 'Queued in Spotify' })).toBeVisible();
  await open(ada, 'Room');
  await expect(nowPlaying(ada)).toHaveText('Copper Sky');
  await expect(listener(ada, 'You')).toContainText(together);
  await ada.getByRole('button', { name: 'Skip for everyone' }).click();
  await expect(nowPlaying(ada)).toHaveText('Orbit Song');
});

test('everyone hears what someone does in Spotify', async ({ visit }) => {
  const ada = await visit('ada');
  const path = await startRoom(ada);
  const ben = await join(visit, 'ben', path);
  await open(ben, 'Room');
  const everyoneHears = async (title: string) => {
    await expect(nowPlaying(ben)).toHaveText(title, { timeout: 15_000 });
    await expect(listener(ben, 'You')).toContainText(together, { timeout: 10_000 });
  };
  await inSpotify('ada', 'start?playlist=friday');
  await everyoneHears('Night Bus Home');
  await inSpotify('ada', 'next');
  await everyoneHears('Second Balcony');
  await inSpotify('ben', 'start?playlist=road');
  await everyoneHears('Two Cities, One Rain');

  await inSpotify('ben', 'pause');
  await expect(ben.getByRole('heading', { name: 'You paused the music' })).toBeVisible({ timeout: 10_000 });
  await inSpotify('ben', 'play');
  await everyoneHears('Two Cities, One Rain');
});

test('someone whose app was closed gets back in', async ({ visit }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await open(ada, 'Library');
  await ada.getByRole('link', { name: /Friday kitchen/ }).click();
  await ada.getByRole('button', { name: 'Add to queue' }).click();
  await expect(ada.getByText('Added 8 songs from Friday kitchen')).toBeVisible();
  await inSpotify('ada', 'close');

  await open(ada, 'Room');
  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  await expect(ada.getByRole('heading', { name: 'Open Spotify to listen' })).toBeVisible();
  await inSpotify('ada', 'open');
  await expect(listener(ada, 'You')).toContainText(together, { timeout: 25_000 });
});

test('the next song starts without anyone touching the app', async ({ visit }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await addSong(ada, 'Intermission');
  await addSong(ada, 'Night Bus Home');
  await open(ada, 'Room');
  await ada.getByRole('button', { name: 'Play for everyone' }).click();
  await expect(nowPlaying(ada)).toHaveText('Night Bus Home', { timeout: 20_000 });
  await expect(listener(ada, 'You')).toContainText(together, { timeout: 10_000 });
});

test('five people fill a room', async ({ visit }) => {
  const ada = await visit('ada');
  const path = await startRoom(ada);
  for (const name of ['ben', 'cleo', 'dana', 'emil'] as const) {
    await expect(ada.getByRole('button', { name: 'Invite' })).toBeVisible();
    await join(visit, name, path);
  }
  await expect(ada.getByRole('heading', { name: '5 people' })).toBeAttached();
  await expect(ada.getByRole('button', { name: 'Invite' })).toHaveCount(0);
});

test('leaving goes back to the start', async ({ visit }) => {
  const ada = await visit('ada');
  await startRoom(ada);
  await ada.getByRole('button', { name: 'Leave the room' }).click();
  await ada.getByRole('dialog').getByRole('button', { name: 'Leave' }).click();
  await expect(ada.getByRole('button', { name: 'Start a room' })).toBeVisible();
});
