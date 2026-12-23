import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { useBackdropClose } from "./useBackdropClose";

it("closes only when the press started beside the dialog", () => {
  const close = vi.fn();
  let backdrop!: ReturnType<typeof useBackdropClose>;
  function Probe() {
    backdrop = useBackdropClose(close);
    return null;
  }
  renderToStaticMarkup(<Probe />);

  const dialog = {};
  const on = (target: object) => ({ target, currentTarget: dialog }) as never;

  // Text selected in a field, mouse released beside the dialog.
  backdrop.onPointerDown(on({}));
  backdrop.onClick(on(dialog));
  expect(close).not.toHaveBeenCalled();

  backdrop.onPointerDown(on(dialog));
  backdrop.onClick(on(dialog));
  expect(close).toHaveBeenCalledOnce();
});
