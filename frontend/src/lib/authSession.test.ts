import { afterEach, describe, expect, it, vi } from "vitest";
import { authFetch, clearSession, flushPreferences, preferenceStorage, startSession } from "./authSession";
const user = { id: "one", username: "one", role: "reader" as const };
afterEach(() => { clearSession(); vi.unstubAllGlobals(); });
describe("account isolation", () => {
  it("adds CSRF to mutations and aborts requests on logout", async () => {
    startSession(user, "csrf-one", {});
    const mock = vi.fn().mockResolvedValue(new Response("{}")); vi.stubGlobal("fetch", mock);
    await authFetch("/api/books/fixture/progress", { method: "PUT" });
    const options = mock.mock.calls[0][1]; expect(options.headers.get("X-Hermes-CSRF")).toBe("csrf-one");
    clearSession(); expect(options.signal.aborted).toBe(true);
    await expect(authFetch("/api/books")).rejects.toThrow("Session ended");
  });
  it("aborts requests without AbortSignal.any", async () => {
    const native = AbortSignal.any;
    AbortSignal.any = undefined as never;
    try {
      const mock = vi.fn().mockImplementation(async () => new Response("{}")); vi.stubGlobal("fetch", mock);
      startSession(user, "csrf-one", {});
      const own = new AbortController(); const other = new AbortController();
      await authFetch("/api/books", { signal: own.signal });
      await authFetch("/api/books", { signal: other.signal });
      const [first, second] = mock.mock.calls.map(call => call[1].signal);
      own.abort(); expect([first.aborted, second.aborted]).toEqual([true, false]);
      clearSession(); expect(second.aborted).toBe(true);
      startSession(user, "csrf-one", {});
      await authFetch("/api/books", { signal: own.signal });
      expect(mock.mock.calls[2][1].signal.aborted).toBe(true);
    } finally { AbortSignal.any = native; }
  });
  it("rejects a response delivered after switching accounts", async () => {
    let resolve!: (response: Response) => void;
    vi.stubGlobal("fetch", vi.fn(() => new Promise<Response>(r => { resolve = r; })));
    startSession(user, "first", {}); const pending = authFetch("/api/books");
    clearSession(); startSession({ ...user, id: "two" }, "second", {});
    resolve(new Response("{}")); await expect(pending).rejects.toThrow("Session changed");
  });
  it("sends only changed preferences, again after a failure", async () => {
    startSession(user, "first", { "hermes.theme": "light", "hermes.hidden": "1" });
    const mock = vi.fn().mockResolvedValueOnce(new Response("", { status: 500 })).mockResolvedValue(new Response("{}"));
    vi.stubGlobal("fetch", mock);
    preferenceStorage.setItem("hermes.hidden", "1");
    preferenceStorage.setItem("hermes.theme", "dark");
    await expect(flushPreferences()).rejects.toThrow("could not be saved");
    await flushPreferences();
    await flushPreferences();
    expect(mock.mock.calls.map(call => call[1].body)).toEqual(['{"hermes.theme":"dark"}', '{"hermes.theme":"dark"}']);
  });
  it("isolates account preferences", () => {
    startSession(user, "first", { "hermes.theme": "light" });
    expect(preferenceStorage.getItem("hermes.theme")).toBe("light");
    clearSession(); startSession({ ...user, id: "two" }, "second", {});
    expect(preferenceStorage.getItem("hermes.theme")).toBeNull();
  });
});
