import { type Browser, type BrowserContextOptions, test as base, expect, type Page } from '@playwright/test';
import { ports } from '../playwright.config.ts';

export type Name = 'ada' | 'ben' | 'cleo' | 'dana' | 'emil';

/** Presses a button in someone's simulated Spotify app. */
export async function inSpotify(name: Name, action: string) {
  const response = await fetch(`http://127.0.0.1:${ports.spotify}/people/${name}/${action}`, {
    method: 'POST',
  });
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
    await use(async (name, path = '/') => {
      await inSpotify(name, 'reset');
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
