import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import { useDragScroll } from "./useDragScroll";

afterEach(() => vi.unstubAllGlobals());

it("scrolls while the mouse drags and keeps short presses as clicks", () => {
  let drag!: ReturnType<typeof useDragScroll>;
  function Probe() {
    drag = useDragScroll();
    return null;
  }
  renderToStaticMarkup(<Probe />);

  const scrollBy = vi.fn();
  vi.stubGlobal("window", { scrollBy });
  const area = { scrollLeft: 100, setPointerCapture: vi.fn() };
  const at = (x: number, y: number, more = {}) =>
    ({ clientX: x, clientY: y, button: 0, buttons: 1, pointerType: "mouse", pointerId: 1, currentTarget: area, ...more }) as never;
  const clickPasses = () => {
    const stopPropagation = vi.fn();
    drag.onClickCapture({ stopPropagation } as never);
    return stopPropagation.mock.calls.length === 0;
  };

  drag.onPointerDown(at(50, 50));
  drag.onPointerMove(at(52, 51));
  drag.onPointerUp();
  expect(area.scrollLeft).toBe(100);
  expect(clickPasses()).toBe(true);

  drag.onPointerDown(at(50, 50));
  drag.onPointerMove(at(20, 60));
  drag.onPointerUp();
  expect(area.scrollLeft).toBe(130);
  expect(scrollBy).toHaveBeenCalledWith({ top: -10, behavior: "instant" });
  expect(clickPasses()).toBe(false);
  expect(clickPasses()).toBe(true);

  // Released outside, and touch, which scrolls by itself.
  drag.onPointerDown(at(50, 50));
  drag.onPointerMove(at(0, 0, { buttons: 0 }));
  drag.onPointerDown(at(50, 50, { pointerType: "touch" }));
  drag.onPointerMove(at(0, 0));
  expect(area.scrollLeft).toBe(130);
});
