import { expect, test } from 'vitest';
import { codeFrom } from './Home.tsx';

test.each([
  ['ABCDE23456', 'ABCDE23456'],
  [' abcde23456 ', 'ABCDE23456'],
  ['https://jam.example.com/r/ABCDE23456?utm=chat', 'ABCDE23456'],
  ['', ''],
])('reads the code from %j', (text, code) => {
  expect(codeFrom(text)).toBe(code);
});
