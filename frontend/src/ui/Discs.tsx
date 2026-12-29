import styles from './Discs.module.css';

/** One ink per person. Where inks overlap they mix, so people in sync become one disc. */
export const inks = ['#3d4ef0', '#ff4f78', '#ffb81f', '#10ad86', '#ff7a33', '#9a55f5'];

export const inkOf = (index: number) => inks[index % inks.length] as string;

export type Disc = { id: string; ink: string; offset: number };

/** Draws each disc `offset` radii away from the center. */
export function Discs({ discs, arrive = false }: { discs: Disc[]; arrive?: boolean }) {
  return (
    <div className={`${styles.discs} ${arrive ? styles.arrive : ''}`} aria-hidden="true">
      {discs.map((disc) => (
        <span
          key={disc.id}
          className={styles.disc}
          style={{ background: disc.ink, translate: `${disc.offset * 50}% 0` }}
        />
      ))}
    </div>
  );
}
