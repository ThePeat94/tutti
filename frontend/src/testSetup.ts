import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, expect, vi } from 'vitest';

// React only warns about mistakes that break the page, like two siblings with the same key.
beforeEach(() => {
  vi.spyOn(console, 'error');
  vi.stubGlobal('scrollTo', () => {});
});

afterEach(() => {
  cleanup();
  expect(vi.mocked(console.error).mock.calls).toEqual([]);
});
