import styles from './Discs.module.css';

/** One light per person. Where lights overlap they get brighter, so people in sync become one white disc. */
export const inks = ['#8c9bff', '#ff7fa3', '#ffc94d', '#45dba9', '#ff9b61'];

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
