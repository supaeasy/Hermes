import { afterEach, expect, test, vi } from "vitest";
import { FULLSCREEN_EVENT, isFullscreen, setFullscreenMode } from "./fullscreen";

afterEach(() => vi.unstubAllGlobals());

function stub(standalone: boolean) {
  const page = Object.assign(new EventTarget(), {
    fullscreenElement: null,
    exitFullscreen: vi.fn(async () => {}),
    documentElement: { requestFullscreen: vi.fn(async () => {}) },
  });
  vi.stubGlobal("navigator", { standalone });
  vi.stubGlobal("document", page);
  return page;
}

test("an app on the home screen never asks the browser for fullscreen", async () => {
  const page = stub(true);
  const changed = vi.fn();
  page.addEventListener(FULLSCREEN_EVENT, changed);

  await setFullscreenMode(true);
  expect(isFullscreen()).toBe(true);
  await setFullscreenMode(false);
  expect(isFullscreen()).toBe(false);

  expect(changed).toHaveBeenCalledTimes(2);
  expect(page.documentElement.requestFullscreen).not.toHaveBeenCalled();
});

test("a browser tab uses the fullscreen of the browser", async () => {
  const page = stub(false);

  await setFullscreenMode(true);
  expect(page.documentElement.requestFullscreen).toHaveBeenCalledOnce();
  expect(isFullscreen()).toBe(false);
});
