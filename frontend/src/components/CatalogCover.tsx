import { useState, type ReactNode } from "react";
import { catalogCoverURL, useCatalogCovers } from "../lib/catalogCovers";

/**
 * Published cover of a catalog issue, loaded only when the reader
 * asked for it. Covers of issues not in the library are greyed out.
 */
export default function CatalogCover({
  issueId,
  missing,
  children,
}: {
  issueId?: number;
  missing: boolean;
  /** Shown while the cover is off, loading or unavailable. */
  children: ReactNode;
}) {
  const [enabled] = useCatalogCovers();
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);

  if (!enabled || !issueId || failed) {
    return <>{children}</>;
  }

  return (
    <span className={`catalog-cover${missing ? " catalog-cover-missing" : ""}`}>
      {!loaded && children}
      {/* Transparent until loaded: hidden lazy images would never load. */}
      <img
        src={catalogCoverURL(issueId)}
        alt=""
        loading="lazy"
        decoding="async"
        draggable={false}
        className={loaded ? "catalog-cover-loaded" : ""}
        onLoad={() => setLoaded(true)}
        onError={() => setFailed(true)}
      />
    </span>
  );
}

/** Switches published covers of missing issues on and off. */
export function CatalogCoverToggle() {
  const [enabled, setEnabled] = useCatalogCovers();

  return (
    <button
      type="button"
      className="catalog-cover-toggle"
      aria-pressed={enabled}
      title="Shows published covers of issues without a cover of their own. Issues you do not own appear greyed out."
      onClick={() => setEnabled(!enabled)}
    >
      Load covers
    </button>
  );
}
