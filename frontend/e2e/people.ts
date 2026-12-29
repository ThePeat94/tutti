import { type Browser, type BrowserContextOptions, test as base, expect, type Page } from '@playwright/test';

export type Name = 'ada' | 'ben';

const fakeSpotify = 'http://127.0.0.1:8190';

/** Presses a button in someone's simulated Spotify app. */
export async function inSpotify(name: Name, action: 'play' | 'pause' | 'open' | 'close' | 'reset') {
  const response = await fetch(`${fakeSpotify}/people/${name}/${action}`, { method: 'POST' });
  expect(response.ok).toBe(true);
}

export async function logIn(page: Page, name: Name) {
  await page.getByRole('link', { name: 'Log in with Spotify' }).click();
  await page.getByRole('link', { name: `Continue as ${name}` }).click();
}

type People = { visit: (name: Name, path?: string) => Promise<Page> };

/** Gives everyone their own browser and leaves the room at the end. */
export const test = base.extend<People>({
  visit: async ({ browser, contextOptions, baseURL }, use) => {
    const pages: Page[] = [];
    await inSpotify('ada', 'reset');
    await inSpotify('ben', 'reset');
    await use(async (name, path = '/') => {
      const page = await open(browser, { ...contextOptions, baseURL });
      pages.push(page);
      await page.goto(path);
      await logIn(page, name);
      return page;
    });
    for (const page of pages) {
      await page.evaluate(async () => {
        const { room } = await (await fetch('/api/me')).json();
        if (room) await fetch(`/api/rooms/${room}/leave`, { method: 'POST' });
      });
      await page.context().close();
    }
  },
});

async function open(browser: Browser, options: BrowserContextOptions) {
  const context = await browser.newContext(options);
  return context.newPage();
}

export { expect };
