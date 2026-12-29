import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import styles from './notice.module.css';

type Notify = (message: string) => void;

const NoticeContext = createContext<Notify>(() => {});

export const useNotice = () => useContext(NoticeContext);

/** Runs an action and shows its error, because every button can fail while offline. */
export function useAttempt() {
  const notify = useNotice();
  return useCallback(
    async (action: () => Promise<unknown>) => {
      try {
        await action();
        return true;
      } catch (error) {
        notify(error instanceof Error ? error.message : 'That did not work. Try again.');
        return false;
      }
    },
    [notify],
  );
}

export function NoticeProvider({ children }: { children: ReactNode }) {
  const [notice, setNotice] = useState<{ message: string } | null>(null);
  const notify = useMemo<Notify>(() => (message) => setNotice({ message }), []);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(null), 5000);
    return () => clearTimeout(timer);
  }, [notice]);

  return (
    <NoticeContext value={notify}>
      {children}
      <div role="status" className={styles.area}>
        {notice && <p className={styles.notice}>{notice.message}</p>}
      </div>
    </NoticeContext>
  );
}
