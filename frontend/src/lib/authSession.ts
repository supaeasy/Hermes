export type Account = { id: string; username: string; role: "admin" | "reader" };
let csrf = "";
let account: Account | null = null;
let epoch = 0;
let preferences: Record<string, string> = {};
let pending: ReturnType<typeof setTimeout> | undefined;
let controller = new AbortController();

export function currentAccount() { return account; }
export function sessionEpoch() { return epoch; }
export function isAdministrator() { return account?.role === "admin"; }

export function startSession(user: Account, token: string, values: Record<string, string>) {
  controller.abort(); clearTimeout(pending);
  account = user; csrf = token; preferences = values; epoch++;
  controller = new AbortController();
}

export function clearSession() {
  controller.abort(); clearTimeout(pending); account = null; csrf = ""; preferences = {}; epoch++;
  try { for (const key of Object.keys(sessionStorage)) if (key.startsWith("hermes.")) sessionStorage.removeItem(key); } catch { /* storage may be disabled */ }
}

// Safari before version 17.4 lacks AbortSignal.any.
function anySignal(signals: AbortSignal[]) {
  if (AbortSignal.any) return AbortSignal.any(signals);
  const either = new AbortController();
  for (const signal of signals) {
    if (signal.aborted) either.abort(signal.reason);
    else signal.addEventListener("abort", () => either.abort(signal.reason), { signal: either.signal });
  }
  return either.signal;
}

export async function authFetch(input: RequestInfo | URL, init: RequestInit = {}) {
  if (!account) throw new DOMException("Session ended", "AbortError");
  const generation = epoch;
  const headers = new Headers(init.headers);
  headers.set("X-Hermes-Account", account.id);
  if (!['GET', 'HEAD'].includes((init.method || 'GET').toUpperCase())) headers.set("X-Hermes-CSRF", csrf);
  const signal = init.signal ? anySignal([init.signal, controller.signal]) : controller.signal;
  const response = await fetch(input, { ...init, headers, signal, credentials: "same-origin" });
  if (generation !== epoch) throw new DOMException("Session changed", "AbortError");
  if (response.status === 401) { clearSession(); window.dispatchEvent(new Event("hermes-session-ended")); }
  return response;
}

// Authenticated preferences live in account storage; public theme preference is device-only.
export const preferenceStorage = {
  getItem(key: string) { return account ? preferences[key] ?? null : localStorage.getItem(key); },
  setItem(key: string, value: string) {
    if (!account) { localStorage.setItem(key, value); return; }
    preferences[key] = value;
    clearTimeout(pending);
    const generation = epoch;
    pending = setTimeout(() => {
      if (generation !== epoch) return;
      void flushPreferences().catch(() => window.dispatchEvent(new Event("hermes-preference-error")));
    }, 350);
  },
};

export async function flushPreferences() {
  clearTimeout(pending);
  if (account) {
    const response = await authFetch("/api/account/preferences", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(preferences) });
    if (!response.ok) throw new Error("Preferences could not be saved. Please retry.");
  }
}
