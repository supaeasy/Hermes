import React, { useEffect, useState } from "react";
import { Account, clearSession, startSession } from "../lib/authSession";
import { forgetBackground, rememberedCovers, rememberBackground, backgroundNeedsRefresh, requestBackgroundRefresh } from "../lib/loginBackground";
import { loadTheme, saveTheme, THEMES, ThemeId } from "../lib/themes";

import { version } from "../../package.json";
import { loadLanguage } from "../i18n/language";
import HermesLogo from "./HermesLogo";
import LoginMosaic from "./LoginMosaic";
import "../auth.css";

const channel = typeof BroadcastChannel !== "undefined" ? new BroadcastChannel("hermes-account") : null;
export function resetAccountPage() {
  clearSession(); channel?.postMessage("changed"); window.location.reload();
}

function randomizedRememberedCovers() {
  const covers = [...rememberedCovers()];
  for (let i = covers.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [covers[i], covers[j]] = [covers[j], covers[i]];
  }
  return covers;
}
export default function AuthGate({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<Account | null>(null);
  const [checking, setChecking] = useState(true);
  const [setup, setSetup] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const [theme, setTheme] = useState<ThemeId>(loadTheme);
  const [covers, setCovers] = useState(randomizedRememberedCovers);
  const [paused, setPaused] = useState(false);
  const [hidden, setHidden] = useState(document.hidden);
  useEffect(() => {
    const reset = () => { clearSession(); window.location.reload(); };
    const visibility = () => setHidden(document.hidden);
    const preferenceError = () => setError("Preferences could not be saved. Check your connection and retry.");
    const restored = (event: PageTransitionEvent) => { if (event.persisted) reset(); };
    channel?.addEventListener("message", reset);
    window.addEventListener("hermes-session-ended", reset);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("hermes-preference-error", preferenceError);
    window.addEventListener("pageshow", restored);
    let alive = true;
    void (async () => {
      try {
        const response = await fetch("/api/auth/me", { cache: "no-store" });
        if (response.ok) {
          const session = await response.json() as { user: Account; csrf: string };
          const prefs = await fetch("/api/account/preferences", { cache: "no-store", headers: { "X-Hermes-Account": session.user.id } });
          if (!prefs.ok) throw new Error("Unable to load account preferences");
          const values = await prefs.json();
          if (alive) {
            try {
              if (sessionStorage.getItem("hermes.session.account") !== session.user.id) clearSession();
              sessionStorage.setItem("hermes.session.account", session.user.id);
            } catch { clearSession(); }
            startSession(session.user, session.csrf, values); loadLanguage(); setUser(session.user);
          }
        } else if (response.status === 401) {
          const status = await fetch("/api/auth/status", { cache: "no-store" });
          if (!status.ok) throw new Error("Authentication is unavailable");
          const result = await status.json(); if (alive) setSetup(result.setupRequired);
        } else throw new Error("Authentication is unavailable. Check server configuration.");
      } catch (e) { if (alive) setError(e instanceof Error ? e.message : "Unable to connect"); }
      finally { if (alive) setChecking(false); }
    })();
    return () => { alive = false; channel?.removeEventListener("message", reset); window.removeEventListener("hermes-session-ended", reset); document.removeEventListener("visibilitychange", visibility); window.removeEventListener("hermes-preference-error", preferenceError); window.removeEventListener("pageshow", restored); };
  }, []);
  useEffect(() => {
    if (!user || !backgroundNeedsRefresh()) return;
    const timer = window.setTimeout(() => {
      if (!document.hidden) void rememberBackground().catch(() => {});
    }, 2500);
    return () => clearTimeout(timer);
  }, [user]);
  async function login(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError("");
    const values = new FormData(event.currentTarget);
    try {
      const response = await fetch("/api/auth/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ username: values.get("username"), password: values.get("password") }) });
      if (!response.ok) throw new Error(response.status === 429 ? "Too many attempts. Please wait a minute." : "Unable to sign in. Check your credentials and server configuration.");
      requestBackgroundRefresh();
      resetAccountPage();
    } catch (e) { setError(e instanceof Error ? e.message : "Unable to sign in"); setBusy(false); }
  }
  if (checking) return <div className="auth-loading" role="status">Opening Hermes…</div>;
  if (user) return <>{error && <div role="alert">{error}</div>}{children}</>;
  return <main className="library-shell auth-shell" data-theme={theme}>
    {covers.length > 0 && <LoginMosaic covers={covers} paused={paused || hidden} />}
    <div className="auth-shade" />
    <section className="auth-card">
      <div className="auth-brand"><HermesLogo /></div><p className="auth-eyebrow">YOUR PERSONAL LIBRARY</p><h1 className="auth-title">Your private universe</h1><p className="auth-tagline">Every story. Your library.</p>
      {setup ? <div className="setup-message"><h2>Welcome to your library</h2><p>Create the first administrator using the local <code>hermes-admin setup</code> command, then start the library server again.</p><p>Setup requires access to the server. No one can claim this library from the sign-in page.</p><button onClick={() => window.location.reload()}>Check again</button></div> : <form onSubmit={login}>
        <label htmlFor="username">Username</label><input id="username" name="username" autoComplete="username" required minLength={3} maxLength={64} autoFocus />
        <label htmlFor="password">Password</label><input id="password" name="password" type="password" autoComplete="current-password" required maxLength={1024} />
        <button className="auth-primary" disabled={busy}>{busy ? "Signing in…" : "Enter your library"}</button>
      </form>}
      {error && <p className="auth-error" role="alert">{error}</p>}
      <details className="auth-login-settings" style={{ marginTop: 16, textAlign: "center" }}>
        <summary style={{ cursor: "pointer", fontSize: 12, opacity: 0.7 }}>Appearance &amp; privacy</summary>
        <div className="auth-options">
          <label>Appearance
            <select value={theme} onChange={e => {
              const value = e.target.value as ThemeId;
              saveTheme(value);
              setTheme(value);
            }}>
              {THEMES.map(t => <option value={t.id} key={t.id}>{t.name}</option>)}
            </select>
          </label>
        </div>
        <div className="auth-background-controls">
          {covers.length > 0 && <button onClick={() => setPaused(!paused)}>{paused ? "Resume animation" : "Pause animation"}</button>}
          <button onClick={() => { forgetBackground(); setCovers([]); }}>Disable and forget</button>
        </div>
        <p className="auth-privacy">This browser can remember comic thumbnails after sign-in. They remain visible after logout. Disable and forget here or in My Account.</p>
      </details>
      <p className="auth-footer">{`Hermes v${version} · Your collection. Your private escape.`}</p>
    </section>
  </main>;
}
