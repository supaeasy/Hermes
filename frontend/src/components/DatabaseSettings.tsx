import { useEffect, useState } from "react";
import { formatSize, getDatabases, updateDatabases } from "../lib/api";
import type { DatabaseInfo, DatabasesStatus } from "../lib/api";

const DATABASES: Record<DatabaseInfo["id"], {
  name: string;
  description: string;
  source: string;
  url: string;
}> = {
  catalog: {
    name: "Comic catalog",
    description: "Series, credits, characters and summaries of English and German comics. Used for cover recognition, metadata, universes and realities.",
    source: "Grand Comics Database, CC BY-SA 4.0",
    url: "https://www.comics.org/",
  },
  lists: {
    name: "Reading lists",
    description: "Reading orders and the fictional chronology of DC, Marvel, Spawn and others. Translated comics count through their original issues.",
    source: "CBL-ReadingLists community project",
    url: "https://github.com/DieselTech/CBL-ReadingLists",
  },
};

/** Describes the installed version in a few words. */
export function versionLabel(database: DatabaseInfo): string {
  const date = (version: string) => version.slice(0, 10);

  if (!database.installed) return "Not installed";

  const installed = database.installed === "0"
    ? "Installed by hand"
    : `Installed: ${date(database.installed)}`;

  if (database.update) return `${installed}. Available: ${date(database.available)}`;

  return database.available ? `${installed}. Up to date` : installed;
}

/**
 * Shows the optional databases, downloads them and follows the
 * progress through the restart of Hermes.
 */
export default function DatabaseSettings() {
  const [status, setStatus] = useState<DatabasesStatus | null>(null);
  const [restarting, setRestarting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const working = Boolean(status?.working);

  useEffect(() => {
    if (busy) return;

    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;

    async function refresh() {
      try {
        const next = await getDatabases(controller.signal);
        if (!controller.signal.aborted) {
          setStatus(next);
          setRestarting(false);
          setError("");
        }
      } catch (e) {
        if (controller.signal.aborted) return;
        // Hermes is unreachable for a moment after a download.
        if (working) setRestarting(true);
        else setError(String(e));
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(refresh, 2000);
      }
    }

    void refresh();

    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [busy, working]);

  async function update() {
    setBusy(true);
    setError("");

    try {
      setStatus(await updateDatabases());
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  }

  const pending = status?.databases.filter(item => item.update) ?? [];
  const missing = pending.some(item => !item.installed);

  return (
    <section className="settings-section">
      <div className="settings-section-heading">
        <div>
          <h2>Databases</h2>
          <p>Download and update the data behind recognition, metadata, reading orders and timelines.</p>
        </div>
      </div>

      {(error || status?.error) && (
        <div className="generation-error" role="alert">{error || status?.error}</div>
      )}

      {!status ? (
        !error && (
          <div className="settings-message" role="status">
            Looking for new versions...
          </div>
        )
      ) : (
        <>
          <div className="settings-library-list">
            {status.databases.map(item => (
              <article key={item.id} className="settings-library-card">
                <div className="settings-library-info">
                  <h3>{DATABASES[item.id].name}</h3>
                  <p>{DATABASES[item.id].description}</p>
                  <div className="settings-library-details">
                    <span>{versionLabel(item)}</span>
                    <a href={DATABASES[item.id].url} target="_blank" rel="noreferrer">
                      {DATABASES[item.id].source}
                    </a>
                  </div>
                </div>
              </article>
            ))}
          </div>

          <div className="generation-panel">
            {restarting ? (
              <p role="status">Hermes restarts with the new databases...</p>
            ) : status.working ? (
              <>
                <p role="status">
                  Downloading {status.current
                    ? DATABASES[status.current as DatabaseInfo["id"]].name.toLowerCase()
                    : "databases"}
                  {status.done > 0 && `: ${formatSize(status.done)}`}
                  {status.total > 0 && ` of ${formatSize(status.total)}`}
                </p>
                <progress
                  className="generation-progress"
                  value={status.total > 0 ? status.done : undefined}
                  max={status.total > 0 ? status.total : undefined}
                  aria-label="Download"
                />
              </>
            ) : (
              <>
                <p>
                  {status.checkError || (pending.length > 0
                    ? "Hermes restarts by itself after the download, which interrupts reading for a few seconds."
                    : "All databases are up to date.")}
                </p>
                <div className="generation-actions">
                  <button
                    type="button"
                    className="library-dialog-primary"
                    disabled={busy || pending.length === 0}
                    onClick={() => void update()}
                  >
                    {missing ? "Download" : "Update"}
                  </button>
                </div>
              </>
            )}
          </div>
        </>
      )}
    </section>
  );
}
