import { IconMusic } from '@tabler/icons-react';
import styles from './Cover.module.css';

type Props = { url: string; size: number; className?: string; lazy?: boolean };

/** The picture of a song or a playlist. Some have none, like a playlist that is still empty. */
export function Cover({ url, size, className = '', lazy }: Props) {
  if (!url) {
    return (
      <span
        className={`${styles.missing} ${className}`}
        style={{ '--size': `${size}px` } as React.CSSProperties}
      >
        <IconMusic size={Math.min(size / 2, 64)} aria-hidden="true" />
      </span>
    );
  }
  return (
    <img
      className={`${styles.cover} ${className}`}
      src={url}
      alt=""
      width={size}
      height={size}
      loading={lazy ? 'lazy' : undefined}
      draggable={false}
    />
  );
}
