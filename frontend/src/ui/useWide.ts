import { useSyncExternalStore } from 'react';

const query = '(width >= 60rem)';

/** Is there room for two columns? The stylesheets use the same width. */
export function useWide() {
  return useSyncExternalStore(
    (changed) => {
      const wide = matchMedia(query);
      wide.addEventListener('change', changed);
      return () => wide.removeEventListener('change', changed);
    },
    () => matchMedia(query).matches,
  );
}
