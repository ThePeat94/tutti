import { type PointerEvent, type ReactNode, useRef, useState } from 'react';
import styles from './Swipeable.module.css';

export type SwipeAction = { label: string; icon: ReactNode; run: () => void };

type Props = { onRight?: SwipeAction; onLeft?: SwipeAction; children: ReactNode };

/** How far a finger has to go, and how far it may go before the row follows more slowly. */
const enough = 72;

/**
 * Runs an action when the content is swiped aside. It only answers to fingers and pens,
 * so everything it does needs a button as well.
 */
export function Swipeable({ onRight, onLeft, children }: Props) {
  const front = useRef<HTMLDivElement>(null);
  const swipe = useRef<{ id: number; x: number; y: number; moving: boolean } | null>(null);
  const swiped = useRef(false);
  const [shown, setShown] = useState<{ to: 'right' | 'left'; armed: boolean } | null>(null);
  const action = shown?.to === 'left' ? onLeft : onRight;

  const place = (distance: number) => {
    if (front.current) front.current.style.translate = distance ? `${distance}px 0` : '';
  };
  const start = (event: PointerEvent) => {
    swiped.current = false;
    if (event.pointerType === 'mouse' || !event.isPrimary) return;
    swipe.current = { id: event.pointerId, x: event.clientX, y: event.clientY, moving: false };
  };
  const move = (event: PointerEvent) => {
    const current = swipe.current;
    if (!current || event.pointerId !== current.id) return;
    const x = event.clientX - current.x;
    const y = event.clientY - current.y;
    if (!current.moving) {
      if (Math.max(Math.abs(x), Math.abs(y)) < 10) return;
      if (Math.abs(x) < Math.abs(y) * 1.2) {
        swipe.current = null;
        return;
      }
      current.moving = true;
      swiped.current = true;
      front.current?.setPointerCapture(current.id);
    }
    const to = x > 0 ? 'right' : 'left';
    if (!(to === 'right' ? onRight : onLeft)) {
      place(0);
      setShown(null);
      return;
    }
    const armed = Math.abs(x) >= enough;
    place(armed ? Math.sign(x) * (enough + (Math.abs(x) - enough) * 0.3) : x);
    if (shown?.to !== to || shown.armed !== armed) {
      if (armed) navigator.vibrate?.(10);
      setShown({ to, armed });
    }
  };
  const end = (event: PointerEvent) => {
    if (event.type === 'pointerup' && swipe.current?.moving && shown?.armed) action?.run();
    swipe.current = null;
    place(0);
    setShown(null);
  };

  return (
    <div className={styles.swipeable}>
      {shown && action && (
        <span
          className={`${styles.behind} ${styles[shown.to]} ${shown.armed ? styles.armed : ''}`}
          aria-hidden="true"
        >
          {action.icon}
          {action.label}
        </span>
      )}
      <div
        ref={front}
        className={`${styles.front} ${shown ? styles.moving : ''}`}
        onPointerDown={start}
        onPointerMove={move}
        onPointerUp={end}
        onPointerCancel={end}
        onClickCapture={(event) => swiped.current && event.stopPropagation()} // a swipe is no touch
      >
        {children}
      </div>
    </div>
  );
}
