import { beforeEach } from "vitest";
import { startSession, clearSession } from "./authSession";
beforeEach(() => startSession({ id: "fixture", username: "fixture", role: "admin" }, "fixture-csrf", {}));
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  getBooks,
  getLibraries,
  createLibrary,
  configureLibrary,
  scanLibrary,
  type LibraryInput,
} from "./api";

const input: LibraryInput = {
  name: "Manga",
  rootPath: "/test/manga",
  type: "manga",
};

/**
 * Installs a mocked fetch response for an API test.
 */
function mockResponse(body: unknown, status = 200) {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(body), {
      status,
      headers: {
        "Content-Type": "application/json",
      },
    })
  );

  vi.stubGlobal("fetch", fetchMock);

  return fetchMock;
}

afterEach(() => { clearSession();
  vi.unstubAllGlobals();
});

describe("Library API", () => {
  it("retrieves registered libraries", async () => {
    const fetchMock = mockResponse([]);

    expect(await getLibraries()).toEqual([]);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/libraries",
      expect.objectContaining({
        cache: "no-store",
      })
    );
  });

  it("creates a library using POST", async () => {
    const fetchMock = mockResponse({ id: "manga" }, 201);

    await createLibrary(input);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/libraries",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify(input),
      })
    );
  });

  it("configures a library using PUT", async () => {
    const fetchMock = mockResponse({ id: "default" });

    await configureLibrary("default", input);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/libraries/default",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify(input),
      })
    );
  });

  it("scans an individual library using POST", async () => {
    const result = {
      libraryId: "manga",
      added: 10,
      total: 10,
    };

    const fetchMock = mockResponse(result);

    expect(await scanLibrary("manga")).toEqual(result);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/libraries/manga/scan",
      expect.objectContaining({
        method: "POST",
      })
    );
  });

  it("includes library filters in book requests", async () => {
    const fetchMock = mockResponse({
      books: [],
      total: 0,
    });

    await getBooks(
      "Batman", "cbz", 48, 96,
      undefined, "unread", "comics"
    );

    const url = new URL(
      fetchMock.mock.calls[0][0],
      "http://localhost"
    );

    expect(url.searchParams.get("libraryId")).toBe("comics");
    expect(url.searchParams.get("search")).toBe("Batman");
    expect(url.searchParams.get("format")).toBe("cbz");
    expect(url.searchParams.get("status")).toBe("unread");
    expect(url.searchParams.get("limit")).toBe("48");
    expect(url.searchParams.get("offset")).toBe("96");
  });

  it("preserves global browsing without a library filter", async () => {
    const fetchMock = mockResponse({
      books: [],
      total: 0,
    });

    await getBooks();

    const url = new URL(
      fetchMock.mock.calls[0][0],
      "http://localhost"
    );

    expect(url.searchParams.has("libraryId")).toBe(false);
  });

  it("preserves JSON server error messages", async () => {
    mockResponse({
      error: "Directory overlaps another library",
    }, 400);

    await expect(createLibrary(input)).rejects.toThrow(
      "Directory overlaps another library"
    );
  });

  it("preserves plain-text server error messages", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("Library root not allowed", {
          status: 403,
        })
      )
    );

    await expect(scanLibrary("manga")).rejects.toThrow(
      "Library root not allowed"
    );
  });

  it("forwards cancellation signals", async () => {
    const fetchMock = mockResponse([]);
    const controller = new AbortController();

    await getLibraries(controller.signal);

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/libraries",
      expect.objectContaining({
        signal: expect.any(AbortSignal),
      })
    );
    controller.abort();
    expect(fetchMock.mock.calls[0][1].signal.aborted).toBe(true);
  });
});
