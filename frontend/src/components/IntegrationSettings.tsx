import { useEffect, useState } from "react";
import { translate } from "../i18n/language";
import { authFetch } from "../lib/authSession";
import "../integrations.css";

type MetronStatus = {
  credentialEntryAllowed: boolean;
  enabled: boolean;
  configured: boolean;
  artworkEnabled: boolean;
  credentialSource: string;
  available: boolean;
  issues: number;
  issuesChecked: number;
  issuesFound: number;
  error: string;
  website: string;
};

export default function IntegrationSettings() {
  const [status, setStatus] = useState<MetronStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [connection, setConnection] = useState("");
  const [revision, setRevision] = useState(0);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState(false);
  const [method, setMethod] = useState<"token" | "basic">("token");
  const [token, setToken] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [notice, setNotice] = useState("");

  function closeCredentials() {
    setEditing(false);
    setToken("");
    setUsername("");
    setPassword("");
  }

  async function saveConfiguration(
    enabled: boolean,
    artworkEnabled: boolean,
    credentialAction: "keep" | "replace" | "remove" | "environment" = "keep",
  ) {
    if (busy || saving) return;

    setSaving(true);
    setError("");
    setConnection("");
    setNotice("");

    try {
      const payload = {
        enabled,
        artworkEnabled,
        credentialAction,
        ...(credentialAction === "replace"
          ? {
              credentials: method === "token"
                ? { token: token.trim() }
                : { username: username.trim(), password }
            }
          : {}),
      };

      const response = await authFetch(
        "/api/settings/integrations/metron",
        {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        }
      );

      if (!response.ok) {
        throw new Error("Unable to save Metron configuration. Check server settings and credentials.");
      }

      const result: MetronStatus = await response.json();

      setStatus(result);
      closeCredentials();
      setNotice("Configuration saved.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Configuration failed.");
    } finally {
      setSaving(false);
    }
  }

  useEffect(() => {
    const controller = new AbortController();

    async function load() {
      try {
        const response = await authFetch(
          "/api/settings/integrations/metron",
          { signal: controller.signal }
        );

        if (!response.ok) {
          throw new Error("Unable to load integration settings.");
        }

        const data: MetronStatus = await response.json();

        if (!controller.signal.aborted) {
          setStatus(data);
          setError("");
        }
      } catch (e) {
        if (!controller.signal.aborted) {
          setError(e instanceof Error ? e.message : "Integration unavailable.");
        }
      }
    }

    void load();
    const timer = setInterval(() => void load(), 10000);

    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, [revision]);

  async function testConnection() {
    setBusy(true);
    setError("");
    setConnection("");

    try {
      const response = await authFetch(
        "/api/settings/integrations/metron/test",
        { method: "POST" }
      );

      const result = await response.json();

      if (!response.ok) {
        throw new Error(result.error || "Connection failed.");
      }

      setConnection(
        `Connection successful - ${result.latencyMs} ms`
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Connection failed.");
    } finally {
      setBusy(false);
    }
  }

  const state = !status
    ? "Loading"
    : !status.enabled
      ? "Disabled"
      : !status.configured
        ? "Not configured"
        : connection
          ? "Connected"
          : "Ready to connect";

  return (
    <section className="settings-section integrations-settings">
      <div className="settings-section-heading">
        <div>
          <h2>Integrations</h2>
          <p>Extend your library with optional connected services.</p>
        </div>
      </div>

      <article className="integration-card">
        <div className="integration-provider-header">
          <div className="integration-provider-mark" aria-hidden="true">
            <svg viewBox="0 0 48 48" fill="none">
              <path d="M9 35V13L24 27L39 13V35"
                stroke="currentColor"
                strokeWidth="4"
                strokeLinecap="round"
                strokeLinejoin="round" />
            </svg>
          </div>

          <div className="integration-provider-name">
            <span className="integration-eyebrow">COMIC METADATA</span>
            <h3>Metron</h3>
            <span className="integration-status"
              data-connected={Boolean(connection && status?.enabled)}>
              <i /> {state}
            </span>
          </div>

          <a className="integration-link"
            href="https://metron.cloud/"
            target="_blank"
            rel="noopener noreferrer">
            Website <span aria-hidden="true">&#8599;</span>
          </a>
        </div>

        <p className="integration-description">
          Fills what the comic catalog lacks, such as teams, story arcs
          and summaries. Hermes asks Metron once for every original issue
          in your library and never replaces existing details.
        </p>

        <div className="integration-features">
          <span>Teams</span>
          <span>Story arcs</span>
          <span>Summaries</span>
        </div>

        <div className="integration-divider" />

        <div className="integration-setting-row">
          <div>
            <strong>Integration status</strong>
            <p>Allow Hermes to retrieve reference metadata from Metron.</p>
          </div>
          <button
            type="button"
            role="switch"
            aria-label="Enable Metron integration"
            aria-checked={Boolean(status?.enabled)}
            className="integration-switch"
            disabled={!status || busy || saving || editing ||
              (!status.configured && !status.enabled)}
            onClick={() => status && void saveConfiguration(
              !status.enabled, status.artworkEnabled
            )}
          >
            <span />
          </button>
        </div>

        <div className="integration-credential">
          <label>API credentials</label>
          <div className="integration-credential-field">
            <span>
              {status?.configured
                ? "••••••••••••••••••••••••"
                : "No credentials configured"}
            </span>
            <small>
                {status?.credentialSource === "stored"
                  ? "Encrypted"
                  : status?.credentialSource === "environment"
                    ? "Environment managed"
                    : "Not configured"}
              </small>
          </div>
          <p>Credentials are never sent back to your browser.</p>

          {!editing && (
            <div className="integration-actions">
              <button
                type="button"
                disabled={!status?.credentialEntryAllowed || busy || saving}
                onClick={() => {
                  setError("");
                  setNotice("");
                  setEditing(true);
                }}
              >
                {status?.configured ? "Replace credentials" : "Configure credentials"}
              </button>

              {status?.configured && (
                <button
                  type="button"
                  disabled={busy || saving}
                  onClick={() => {
                    if (window.confirm(translate("Remove Metron credentials and disable the integration?"))) {
                      void saveConfiguration(false, false, "remove");
                    }
                  }}
                >
                  Remove credentials
                </button>
              )}
            </div>
          )}

          {!status?.credentialEntryAllowed && (
            <p className="integration-transport-note">
              Credential entry requires HTTPS or administrator-enabled private HTTP access.
              Existing server-managed credentials can still be used.
            </p>
          )}

          {editing && status?.credentialEntryAllowed && (
            <form
              className="integration-credential-editor"
              onSubmit={event => {
                event.preventDefault();
                void saveConfiguration(
                  status.enabled,
                  status.artworkEnabled,
                  "replace"
                );
              }}
            >
              <label htmlFor="metron-method">Authentication method</label>

              <select
                id="metron-method"
                value={method}
                disabled={saving}
                onChange={event => {
                  setMethod(event.target.value as "token" | "basic");
                  setToken("");
                  setUsername("");
                  setPassword("");
                }}
              >
                <option value="token">API token</option>
                <option value="basic">Username and password</option>
              </select>

              {method === "token" ? (
                <>
                  <label htmlFor="metron-token">API token</label>
                  <input
                    id="metron-token"
                    type="password"
                    autoComplete="off"
                    spellCheck={false}
                    value={token}
                    maxLength={4096}
                    required
                    disabled={saving}
                    onChange={event => setToken(event.target.value)}
                    placeholder="Enter your Metron API token"
                  />
                </>
              ) : (
                <>
                  <label htmlFor="metron-username">Username</label>
                  <input
                    id="metron-username"
                    autoComplete="off"
                    spellCheck={false}
                    value={username}
                    maxLength={256}
                    required
                    disabled={saving}
                    onChange={event => setUsername(event.target.value)}
                  />

                  <label htmlFor="metron-password">Password</label>
                  <input
                    id="metron-password"
                    type="password"
                    autoComplete="new-password"
                    value={password}
                    maxLength={4096}
                    required
                    disabled={saving}
                    onChange={event => setPassword(event.target.value)}
                  />
                </>
              )}

              <p>Credentials are encrypted before being stored by Hermes.</p>

              <div className="integration-actions">
                <button
                  type="submit"
                  className="library-dialog-primary"
                  disabled={saving || (
                    method === "token"
                      ? !token.trim()
                      : !username.trim() || !password
                  )}
                >
                  {saving ? "Saving..." : "Save credentials"}
                </button>

                <button
                  type="button"
                  disabled={saving}
                  onClick={closeCredentials}
                >
                  Cancel
                </button>
              </div>
            </form>
          )}
        </div>

        <div className="integration-actions">
          <button type="button"
            className="library-dialog-primary"
            disabled={busy || saving || editing || !status?.configured || !status?.enabled}
            onClick={() => void testConnection()}>
            {busy ? "Testing connection..." : "Test connection"}
          </button>

          <button type="button"
            disabled={busy || saving || editing}
            onClick={() => setRevision(n => n + 1)}>
            Refresh status
          </button>
        </div>

        {notice && (
          <p className="integration-success" role="status">
            {notice}
          </p>
        )}

        {connection && (
          <p className="integration-success" role="status">
            {connection}
          </p>
        )}

        {error && (
          <p className="integration-error" role="alert">
            {error}
          </p>
        )}

        {!status?.configured && (
          <div className="integration-setup">
            <strong>Get started with Metron</strong>
            <p>
              Visit Metron to learn about its comic database,
              account registration and API access.
            </p>
            <a href="https://metron.cloud/"
              target="_blank"
              rel="noopener noreferrer">
              Explore Metron &#8599;
            </a>
          </div>
        )}

        <div className="integration-divider" />

        {status && !status.available ? (
          <p>Metron needs cover recognition and the comic catalog to know which issues to ask for.</p>
        ) : (
          <>
            <div className="integration-stat-grid">
              <div>
                <span>Requested issues</span>
                <strong>
                  {status
                    ? `${status.issuesChecked.toLocaleString()} / ${status.issues.toLocaleString()}`
                    : "-"}
                </strong>
              </div>
              <div>
                <span>Known to Metron</span>
                <strong>{status?.issuesFound.toLocaleString() ?? "-"}</strong>
              </div>
            </div>

            {status?.enabled && status.issuesChecked < status.issues && !status.error && (
              <p>
                About six issues per minute, because Metron limits requests.
              </p>
            )}

            {status?.error && (
              <p className="integration-error" role="alert">
                The last request failed. Hermes tries again in a few minutes. Test the connection to check your credentials.
              </p>
            )}
          </>
        )}

        <div className="integration-footer">
          <span>Metadata provided by Metron</span>
          <a href="https://metron.cloud/"
            target="_blank"
            rel="noopener noreferrer">
            Support the community &#8599;
          </a>
        </div>
      </article>

      <p className="integration-privacy-note">
        Integrations are optional. Hermes sends only series, issue
        numbers and catalog numbers, never your files or their names.
      </p>
    </section>
  );
}
