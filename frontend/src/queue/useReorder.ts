import { type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from 'react';

type Drag = { id: string; from: number; to: number; offset: number };

/** The page scrolls while someone drags a row to the edge of the screen, faster towards the end. */
const edge = 110;
const fastest = 18; // px per frame
const threshold = 5; // px that a finger moves when it only taps

/** Lets people drag the rows of a list by a handle, or move them with the arrow keys. */
export function useReorder(ids: string[], onMove: (id: string, to: number) => void) {
  const [drag, setDrag] = useState<Drag | null>(null);
  const pointer = useRef({ id: '', start: 0, y: 0, row: 1 });
  const dragging = drag !== null;

  const stop = () => {
    pointer.current.id = '';
    setDrag(null);
  };
  // The places are different ones when a song begins or someone changes the list.
  const order = ids.join();
  useEffect(stop, [order]);

  const follow = () => {
    const { start, y, row } = pointer.current;
    const offset = y + window.scrollY - start;
    setDrag((drag) => {
      if (!drag) return null;
      const to = Math.min(ids.length - 1, Math.max(0, drag.from + Math.round(offset / row)));
      return { ...drag, offset, to };
    });
  };
  const latest = useRef(follow);
  latest.current = follow;

  useEffect(() => {
    if (!dragging) return;
    let frame = requestAnimationFrame(function scroll() {
      const { y } = pointer.current;
      const bottom = window.innerHeight - edge * 1.5; // the player covers a part
      const beyond = Math.min(0, y - edge) + Math.max(0, y - bottom);
      const step = Math.max(-1, Math.min(1, beyond / edge)) * fastest;
      if (step) {
        window.scrollBy(0, step);
        latest.current();
      }
      frame = requestAnimationFrame(scroll);
    });
    return () => cancelAnimationFrame(frame);
  }, [dragging]);

  const handle = (id: string) => ({
    onPointerDown: (event: PointerEvent<HTMLElement>) => {
      if (event.button !== 0) return;
      event.stopPropagation(); // the row would take it for a swipe
      const row = event.currentTarget.closest('li')?.getBoundingClientRect().height || 1;
      pointer.current = { id, start: event.clientY + window.scrollY, y: event.clientY, row };
      event.currentTarget.setPointerCapture(event.pointerId);
    },
    onPointerMove: (event: PointerEvent<HTMLElement>) => {
      const { id: pressed, start } = pointer.current;
      if (pressed !== id) return;
      pointer.current.y = event.clientY;
      if (!drag) {
        if (Math.abs(event.clientY + window.scrollY - start) < threshold) return;
        const from = ids.indexOf(id);
        setDrag({ id, from, to: from, offset: 0 });
      }
      follow();
    },
    onPointerUp: () => {
      if (drag && drag.from !== drag.to) onMove(drag.id, drag.to);
      stop();
    },
    onPointerCancel: stop,
    onLostPointerCapture: stop,
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
      const from = ids.indexOf(id);
      const to = { ArrowUp: from - 1, ArrowDown: from + 1, Home: 0, End: ids.length - 1 }[event.key];
      if (to === undefined) return;
      event.preventDefault();
      if (to === from || to < 0 || to >= ids.length) return;
      onMove(id, to);
      const button = event.currentTarget;
      requestAnimationFrame(() => button.focus()); // moving the row in the page takes the focus away
    },
  });

  /** How far a row makes way for the one that is being dragged. */
  const offsetOf = (index: number) => {
    if (!drag) return 0;
    if (index === drag.from) return drag.offset;
    if (index > drag.from && index <= drag.to) return -pointer.current.row;
    if (index < drag.from && index >= drag.to) return pointer.current.row;
    return 0;
  };
  return { handle, offsetOf, draggedId: drag?.id };
}
