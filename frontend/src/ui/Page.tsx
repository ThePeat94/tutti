import type { ReactNode } from 'react';
import styles from './Page.module.css';

/** The frame of all screens that only ask for one decision. */
export function Page({ children }: { children: ReactNode }) {
  return <main className={styles.page}>{children}</main>;
}
