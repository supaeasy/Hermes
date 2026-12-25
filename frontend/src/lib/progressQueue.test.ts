import { expect, it, vi } from "vitest";
import { createProgressQueue } from "./progressQueue";

it("stores positions in order, each once, and repeats a failed one", async () => {
  const written: string[] = [];
  const write = vi.fn(async (page: number, completed: boolean) => {
    written.push(`${page}${completed ? " finished" : ""}`);
  });
  const save = createProgressQueue(write);

  await Promise.all([save(1, false), save(1, false), save(2, false), save(1, false)]);
  await save(1, true);
  expect(written).toEqual(["1", "2", "1", "1 finished"]);

  write.mockRejectedValueOnce(new Error("offline"));
  await expect(save(3, false)).rejects.toThrow("offline");
  await save(3, false);
  await save(3, false);
  expect(written.slice(4)).toEqual(["3"]);
});
