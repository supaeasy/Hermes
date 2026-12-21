import { preferenceStorage } from "../lib/authSession";
import { german, germanPatterns } from "./german";

/** Languages of the user interface. */
export type Language = "en" | "de";

const STORAGE_KEY = "hermes.language.v1";
const CACHE_LIMIT = 5000;

const cache = new Map<string, string>();
let language: Language = "en";

function saved(storage: { getItem(key: string): string | null }): Language | null {
  try {
    const value = storage.getItem(STORAGE_KEY);
    return value === "de" || value === "en" ? value : null;
  } catch {
    return null;
  }
}

export function currentLanguage(): Language {
  return language;
}

export function setLanguage(next: Language) {
  language = next;
  if (typeof document !== "undefined") document.documentElement.lang = next;
}

/**
 * Applies the language of the account, else the last one used in
 * this browser, else the browser language. Call it again after
 * sign-in; the sign-in page then keeps the language of the account.
 */
export function loadLanguage() {
  const account = saved(preferenceStorage);
  const device = typeof localStorage === "undefined" ? null : saved(localStorage);
  const browser = typeof navigator !== "undefined" && navigator.language?.toLowerCase().startsWith("de") ? "de" : "en";

  setLanguage(account ?? device ?? browser);
  if (account && account !== device) remember(account);
}

function remember(next: Language) {
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {
    // The account still keeps the language.
  }
}

/** Saves the language for the account and for the sign-in page. */
export function saveLanguage(next: Language) {
  remember(next);
  preferenceStorage.setItem(STORAGE_KEY, next);
}

/**
 * Translates a text of the user interface and keeps surrounding
 * spaces. Unknown texts, such as comic titles, stay as they are.
 */
export function translate(text: string): string {
  if (language === "en") return text;

  let result = cache.get(text);

  if (result === undefined) {
    const key = text.trim();
    const found = key && lookup(key);
    result = Object.hasOwn(german, text)
      ? german[text]
      : found ? text.replace(key, () => found) : text;
    if (cache.size >= CACHE_LIMIT) cache.clear();
    cache.set(text, result);
  }

  return result;
}

function lookup(key: string): string | undefined {
  if (Object.hasOwn(german, key)) return german[key];

  for (const [pattern, replacement] of germanPatterns) {
    const match = pattern.exec(key);
    if (match) {
      return replacement.replace(/\$(\d)/g, (_, index) => {
        const part = match[Number(index)] ?? "";
        return lookup(part) ?? part;
      });
    }
  }

  return undefined;
}
