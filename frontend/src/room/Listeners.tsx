import type { Listener } from '../api.ts';
import { Discs, inkOf } from '../ui/Discs.tsx';
import { isListening, statusText } from './format.ts';
import styles from './Listeners.module.css';

const radiiPerSecond = 0.5;
const limit = 1.6;

/** Turns seconds into a distance that shows small differences and stays inside the frame. */
export const offsetOf = (driftMs: number) =>
  Math.max(-limit, Math.min(limit, (driftMs / 1000) * radiiPerSecond));

const headline = (listening: number, all: number) => {
  if (all === 1) return 'Only you so far';
  return listening > 0 && listening < all ? `${listening} of ${all} listening` : `${all} people`;
};

export function Listeners({ listeners, myId }: { listeners: Listener[]; myId: string }) {
  const withInk = listeners.map((listener, index) => ({ ...listener, ink: inkOf(index) }));
  const listening = withInk.filter(isListening);

  return (
    <section className={styles.listeners} aria-labelledby="listeners">
      <h2 id="listeners">{headline(listening.length, listeners.length)}</h2>
      {listening.length > 0 && (
        <div className={styles.discs}>
          <Discs discs={listening.map(({ id, ink, driftMs }) => ({ id, ink, offset: offsetOf(driftMs) }))} />
        </div>
      )}
      <ul>
        {withInk.map((listener) => (
          <li key={listener.id}>
            <span
              className={styles.ink}
              style={{
                borderColor: listener.ink,
                background: isListening(listener) ? listener.ink : undefined,
              }}
            />
            <span className={styles.name}>
              {listener.name}
              {listener.id === myId && ' (you)'}
            </span>
            <span className={styles.status}>{statusText(listener)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
