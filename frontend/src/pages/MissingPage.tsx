import { useEffect, useMemo, useState } from "react";
import SearchPageSetting from "../components/SearchPageSetting";
import { translate } from "../i18n/language";
import {
  getMissingOverview,
  loadHiddenSeries,
  loadSearchPage,
  missingRows,
  missingText,
  saveHiddenSeries,
  searchLink,
  type MissingOverview,
  type MissingRow,
  type WantedComic,
} from "../lib/missing";
import "../missing.css";

const TAB_KEY = "hermes.missing.tab";
const LANGUAGE_KEY = "hermes.missing.language";

/** Issues listed per series before "Show all". */
const FIRST_ISSUES = 20;

type Actions = { copied: string; onCopy: (text: string) => void; searchPage: string; onSetup: () => void };

/** Comics that series and story arcs of the library lack, to search for elsewhere. */
export default function MissingPage({ refreshKey }: { refreshKey: number }) {
  const [overview, setOverview] = useState<MissingOverview | null>(null);
  const [error, setError] = useState("");
  const [arcs, setArcs] = useState(() => sessionStorage.getItem(TAB_KEY) === "arcs");
  const [language, setLanguage] = useState(() => sessionStorage.getItem(LANGUAGE_KEY) || "");
  const [hidden, setHidden] = useState(loadHiddenSeries);
  const [showHidden, setShowHidden] = useState(false);
  const [searchPage, setSearchPage] = useState(loadSearchPage);
  const [setup, setSetup] = useState(false);
  const [copied, setCopied] = useState("");

  useEffect(() => {
    const controller = new AbortController();

    getMissingOverview(controller.signal)
      .then(result => {
        setOverview(result);
        setError("");
      })
      .catch(failure => {
        if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure));
      });

    return () => controller.abort();
  }, [refreshKey]);

  useEffect(() => {
    sessionStorage.setItem(TAB_KEY, arcs ? "arcs" : "");
    sessionStorage.setItem(LANGUAGE_KEY, language);
  }, [arcs, language]);

  const all = useMemo(() => overview && missingRows(overview), [overview]);
  const inLanguage = all?.series.filter(row => !language || row.language === language) ?? [];
  const isHidden = (row: MissingRow) => hidden.includes(row.seriesId);
  const hiddenCount = inLanguage.filter(isHidden).length;
  const rows = arcs ? all?.arcs ?? [] : inLanguage.filter(row => showHidden || !isHidden(row));

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(text);
    } catch {
      // Browsers copy on https:// pages only.
      window.prompt(translate("Copy this text:"), text);
    }
  }

  function toggleHidden(row: MissingRow) {
    const next = isHidden(row) ? hidden.filter(id => id !== row.seriesId) : [...hidden, row.seriesId];
    setHidden(next);
    saveHiddenSeries(next);
  }

  const actions: Actions = {
    copied, onCopy: text => void copy(text), searchPage,
    onSetup: () => {
      setSetup(true);
      window.scrollTo(0, 0);
    },
  };
  const listText = missingText(rows);

  return (
    <>
      <div className="library-heading">
        <div>
          <h1>Missing issues</h1>
          <p>
            {overview
              ? `${overview.series.length} series with gaps, ${overview.complete} complete`
              : "Comics to look for elsewhere"}
          </p>
        </div>
      </div>

      {setup && (
        <SearchPageSetting
          onSaved={address => {
            setSearchPage(address);
            if (address) setSetup(false);
          }}
        />
      )}

      <div className="library-toolbar">
        <div className="format-filters">
          <button type="button" className={arcs ? "" : "filter-active"} aria-pressed={!arcs} onClick={() => setArcs(false)}>
            Series
          </button>
          <button type="button" className={arcs ? "filter-active" : ""} aria-pressed={arcs} onClick={() => setArcs(true)}>
            Story arcs
          </button>
        </div>

        {!arcs && (
          <div className="format-filters">
            {["", "de", "en"].map(item => (
              <button
                key={item}
                type="button"
                className={language === item ? "filter-active" : ""}
                aria-pressed={language === item}
                onClick={() => setLanguage(item)}
              >
                {item === "de" ? "German" : item === "en" ? "English" : "All languages"}
              </button>
            ))}
          </div>
        )}

        {rows.length > 0 && (
          <button type="button" onClick={() => actions.onCopy(listText)}>
            <span aria-live="polite">{copied === listText ? "Copied" : "Copy whole list"}</span>
          </button>
        )}
      </div>

      {error && <div className="library-message" role="alert">{error}</div>}
      {!overview && !error && <div className="library-message" role="status">Comparing your library with the catalog...</div>}
      {overview && rows.length === 0 && (
        <div className="library-message">{arcs ? "No story arc has gaps." : "No series with gaps to show."}</div>
      )}

      <div className="missing-list">
        {rows.map(row => (
          <Row
            key={row.key}
            row={row}
            hidden={isHidden(row)}
            onToggleHidden={row.seriesId ? () => toggleHidden(row) : undefined}
            actions={actions}
          />
        ))}
      </div>

      {!arcs && hiddenCount > 0 && (
        <button type="button" aria-pressed={showHidden} onClick={() => setShowHidden(!showHidden)}>
          {showHidden ? "Leave out hidden series" : `Show hidden series (${hiddenCount})`}
        </button>
      )}

      {!arcs && overview !== null && overview.unmatched > 0 && (
        <p className="missing-note">{`Series without a match in the catalog, not listed here: ${overview.unmatched}`}</p>
      )}
    </>
  );
}

function Row({ row, hidden, onToggleHidden, actions }: {
  row: MissingRow;
  hidden: boolean;
  onToggleHidden?: () => void;
  actions: Actions;
}) {
  const [everything, setEverything] = useState(false);
  const shown = (list: WantedComic[]) => everything ? list : list.slice(0, FIRST_ISSUES);
  const more = row.issues.length > FIRST_ISSUES || row.editions.length > FIRST_ISSUES;
  const owned = row.total - row.issues.length;

  return (
    <details className="missing-row">
      <summary>
        <span className="missing-title">
          <strong translate="no">{row.title}</strong>
          <small translate="no">{[row.publisher, row.gaps].filter(Boolean).join(" · ")}</small>
        </span>
        <span className="series-detail-progress" aria-hidden="true">
          <span style={{ width: `${Math.round(owned / row.total * 100)}%` }} />
        </span>
        <span className="missing-count">{`${row.issues.length} of ${row.total} missing`}</span>
      </summary>

      {row.editions.length > 0 && (
        <>
          <h3>German editions that fill gaps</h3>
          <Comics comics={shown(row.editions)} actions={actions} />
          <h3>Single issues</h3>
        </>
      )}
      <Comics comics={shown(row.issues)} actions={actions} />

      <div className="missing-actions">
        {more && !everything && (
          <button type="button" onClick={() => setEverything(true)}>Show all</button>
        )}
        {onToggleHidden && (
          <button type="button" onClick={onToggleHidden}>{hidden ? "Show series again" : "Hide series"}</button>
        )}
      </div>
    </details>
  );
}

function Comics({ comics, actions }: { comics: WantedComic[]; actions: Actions }) {
  return (
    <ul>
      {comics.map(comic => (
        <li key={comic.key}>
          <span className="missing-title">
            <span translate="no">{comic.title}</span>
            {comic.date && <span className="missing-date" translate="no"> · {comic.date}</span>}
            {comic.name && <small translate="no">{comic.name}</small>}
            {comic.holds && <small>{`Holds ${comic.holds}`}</small>}
            <small translate="no">{comic.isbn ? `ISBN ${comic.isbn}` : comic.term}</small>
          </span>

          <button type="button" aria-label={`Copy: ${comic.term}`} onClick={() => actions.onCopy(comic.term)}>
            <span aria-live="polite">{actions.copied === comic.term ? "Copied" : "Copy"}</span>
          </button>

          {actions.searchPage ? (
            <a
              href={searchLink(actions.searchPage, comic.term)}
              target="_blank"
              rel="noopener noreferrer"
              aria-label={`Search: ${comic.term}`}
            >
              Search
            </a>
          ) : (
            <button type="button" aria-label={`Search: ${comic.term}`} onClick={actions.onSetup}>Search</button>
          )}
        </li>
      ))}
    </ul>
  );
}
