/**
 * Writes reading positions one after the other and skips the one that is
 * already stored. A failed write can be repeated.
 * @param write - Stores a one-based page and the completion flag.
 */
export function createProgressQueue(
  write: (page: number, completed: boolean) => Promise<void>
) {
  let stored = "";
  let last = Promise.resolve();

  return (page: number, completed: boolean): Promise<void> => {
    const key = `${page}:${completed}`;

    last = last.catch(() => {}).then(async () => {
      if (stored === key) return;

      stored = "";
      await write(page, completed);
      stored = key;
    });

    return last;
  };
}
