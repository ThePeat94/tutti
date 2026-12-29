import type { AnchorHTMLAttributes, ButtonHTMLAttributes, ReactNode } from 'react';
import styles from './Button.module.css';

type Look = 'primary' | 'quiet';

export function Button({
  look = 'primary',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { look?: Look }) {
  return <button type="button" className={`${styles.button} ${styles[look]}`} {...props} />;
}

export function ButtonLink({
  look = 'primary',
  children,
  ...props
}: AnchorHTMLAttributes<HTMLAnchorElement> & { look?: Look }) {
  return (
    <a className={`${styles.button} ${styles[look]}`} {...props}>
      {children}
    </a>
  );
}

export function IconButton({
  label,
  children,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; children: ReactNode }) {
  return (
    <button type="button" className={styles.icon} aria-label={label} title={label} {...props}>
      {children}
    </button>
  );
}
