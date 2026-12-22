import { useRef, type MouseEvent, type PointerEvent } from "react";

/** Movement in pixels up to which a press still counts as a click. */
const THRESHOLD = 5;

/**
 * Lets the mouse drag a scroll area: sideways inside the area, up and
 * down with the page. Touch and pen already scroll by themselves.
 */
export function useDragScroll() {
  const last = useRef<{ x: number; y: number } | null>(null);
  const dragged = useRef(false);

  const stop = () => {
    last.current = null;
  };

  return {
    onPointerDown(event: PointerEvent<HTMLElement>) {
      dragged.current = false;
      last.current = event.pointerType === "mouse" && event.button === 0
        ? { x: event.clientX, y: event.clientY }
        : null;
    },

    onPointerMove(event: PointerEvent<HTMLElement>) {
      const from = last.current;
      // The button may have been released outside of the area.
      if (!from || event.buttons !== 1) return stop();

      const x = event.clientX - from.x;
      const y = event.clientY - from.y;

      if (!dragged.current) {
        if (Math.hypot(x, y) < THRESHOLD) return;
        dragged.current = true;
        // Only now: a captured press would no longer click a station.
        event.currentTarget.setPointerCapture(event.pointerId);
      }

      event.currentTarget.scrollLeft -= x;
      window.scrollBy({ top: -y, behavior: "instant" });
      last.current = { x: event.clientX, y: event.clientY };
    },

    onPointerUp: stop,
    onPointerCancel: stop,

    // The end of a drag must not choose what lies below the mouse.
    onClickCapture(event: MouseEvent<HTMLElement>) {
      if (dragged.current) event.stopPropagation();
      dragged.current = false;
    },
  };
}
