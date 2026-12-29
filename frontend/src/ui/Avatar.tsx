import type { Listener } from '../api.ts';
import styles from './Avatar.module.css';

type Props = { person: Pick<Listener, 'name' | 'imageUrl'>; ink: string; size: number; away?: boolean };

/** Shows a person in their light. */
export function Avatar({ person, ink, size, away = false }: Props) {
  return (
    <span
      className={`${styles.avatar} ${away ? styles.away : ''}`}
      style={{ '--ink-of-person': ink, width: size, height: size } as React.CSSProperties}
      aria-hidden="true"
    >
      {person.imageUrl ? (
        <img src={person.imageUrl} alt="" width={size} height={size} />
      ) : (
        <span style={{ fontSize: size * 0.42 }}>{person.name.slice(0, 1).toUpperCase()}</span>
      )}
    </span>
  );
}
