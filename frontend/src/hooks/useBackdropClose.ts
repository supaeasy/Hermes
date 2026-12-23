import { useRef, type MouseEvent, type PointerEvent } from "react";

/**
 * Closes a dialog on a click beside it. A press that starts inside, such
 * as selecting text, also ends in a click on the dialog when the mouse is
 * released beside it, so the press has to start there too.
 */
export function useBackdropClose(close: () => void) {
  const pressed = useRef(false);

  return {
    onPointerDown(event: PointerEvent<HTMLDialogElement>) {
      pressed.current = event.target === event.currentTarget;
    },

    onClick(event: MouseEvent<HTMLDialogElement>) {
      if (pressed.current && event.target === event.currentTarget) close();
    },
  };
}
