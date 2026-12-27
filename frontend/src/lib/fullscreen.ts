/** Reports that the reader entered or left fullscreen. */
export const FULLSCREEN_EVENT = "fullscreenchange";

// iOS draws a close button over every fullscreen page and offers no way to
// hide it. An app on the home screen has no browser bars, so there the
// reader only needs to hide its own controls.
const homeScreenApp = () => (navigator as { standalone?: boolean }).standalone === true;

let appFullscreen = false;

/** Tells whether the reader fills the screen. */
export function isFullscreen(): boolean {
  return homeScreenApp() ? appFullscreen : !!document.fullscreenElement;
}

/** Enters or leaves fullscreen. */
export async function setFullscreenMode(active: boolean): Promise<void> {
  if (homeScreenApp()) {
    appFullscreen = active;
    document.dispatchEvent(new Event(FULLSCREEN_EVENT));
  } else if (active) {
    await document.documentElement.requestFullscreen();
  } else {
    await document.exitFullscreen();
  }
}
