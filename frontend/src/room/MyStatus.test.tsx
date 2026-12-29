import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import { api, roomApi } from '../api.ts';
import { listener } from './fixtures.ts';
import { MyStatus } from './MyStatus.tsx';

function show(status: Parameters<typeof listener>[1]) {
  const actions = { ...roomApi('ABC'), rejoin: vi.fn().mockResolvedValue(undefined) };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MyStatus me={listener('Ada', status)} code="ABC" actions={actions} />
    </QueryClientProvider>,
  );
  return actions;
}

test('says nothing while everything works', () => {
  show({ status: 'in_sync' });
  expect(screen.queryByRole('heading')).toBeNull();
});

test('brings me back after a pause', async () => {
  const actions = show({ status: 'paused' });
  await userEvent.click(screen.getByRole('button', { name: 'Rejoin' }));
  expect(actions.rejoin).toHaveBeenCalledWith();
});

test('lets me choose between my devices', async () => {
  vi.spyOn(api, 'devices').mockResolvedValue([
    { id: '1', name: 'Phone', type: 'Smartphone' },
    { id: '2', name: 'Kitchen', type: 'Speaker' },
  ]);
  const actions = show({ status: 'no_device' });
  await userEvent.click(await screen.findByRole('button', { name: 'Kitchen' }));
  expect(actions.rejoin).toHaveBeenCalledWith('2');
});

test('returns to the room after a new login', () => {
  show({ status: 'login_expired' });
  expect(screen.getByRole('link').getAttribute('href')).toBe('/api/auth/login?next=%2Fr%2FABC');
});
