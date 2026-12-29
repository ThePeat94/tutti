import { useQuery } from '@tanstack/react-query';
import { ApiError, api } from './api.ts';

export const meKey = ['me'];

/** `null` means signed out, `undefined` that the answer is not here yet. */
export function useMe() {
  return useQuery({
    queryKey: meKey,
    queryFn: () =>
      api.me().catch((error) => {
        if (error instanceof ApiError && error.status === 401) return null;
        throw error;
      }),
    retry: 2,
    staleTime: 60_000,
    refetchOnWindowFocus: true,
  });
}
