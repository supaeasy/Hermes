import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  catalogCoverStarted,
  catalogCoverURL,
  setCatalogCovers,
  useCatalogCovers,
} from "../lib/catalogCovers";
import { isAdministrator } from "../lib/authSession";

/** How long a cover must stay in view before it is requested. */
const SETTLE_MS = 400;

/**
 * Published cover of a catalog issue, loaded only on request and only
 * while it is in view. Covers of issues not in the library are greyed out.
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
  const { enabled } = useCatalogCovers();
  const root = useRef<HTMLSpanElement>(null);
  const [visible, setVisible] = useState(false);
  const [failed, setFailed] = useState(false);
  const [notCached, setNotCached] = useState(false);
  const [loaded, setLoaded] = useState(false);
  // Without the switch only covers already on the server are shown.
  const wanted = Boolean(issueId) && (enabled ? !failed : !notCached);

  useEffect(() => {
    if (!wanted || loaded || !root.current) return;

    let timer: ReturnType<typeof setTimeout> | undefined;
    const observer = new IntersectionObserver(entries => {
      clearTimeout(timer);

      if (entries.some(entry => entry.isIntersecting)) {
        timer = setTimeout(() => setVisible(true), SETTLE_MS);
      } else {
        // Scrolled away before it arrived: the request is cancelled.
        setVisible(false);
      }
    }, { threshold: 0.3 });

    observer.observe(root.current);
    return () => {
      clearTimeout(timer);
      observer.disconnect();
    };
  }, [wanted, loaded]);

  const loading = enabled && wanted && visible && !loaded;

  useEffect(() => {
    if (loading) return catalogCoverStarted();
  }, [loading]);

  return (
    <span ref={root} className={`catalog-cover${missing ? " catalog-cover-missing" : ""}`}>
      {!loaded && children}
      {/* 0 means that no issue is certain, and would be shown as text. */}
      {issueId !== undefined && issueId > 0 && ((wanted && visible) || loaded) && (
        <img
          src={catalogCoverURL(issueId, !enabled)}
          alt=""
          decoding="async"
          draggable={false}
          className={loaded ? "catalog-cover-loaded" : ""}
          onLoad={() => setLoaded(true)}
          onError={() => (enabled ? setFailed(true) : setNotCached(true))}
        />
      )}
    </span>
  );
}

/** Switches published covers on, shows how many load, and cancels them. */
export function CatalogCoverToggle() {
  const { enabled, pending } = useCatalogCovers();

  // New covers use the owner's limited GCD requests.
  if (!isAdministrator()) return null;

  if (!enabled) {
    return (
      <button
        type="button"
        className="catalog-cover-toggle"
        title="Shows published covers of the issues in view that have no cover of their own. Issues you do not own appear greyed out."
        onClick={() => setCatalogCovers(true)}
      >
        Load covers
      </button>
    );
  }

  return (
    <span className="catalog-cover-status" role="status">
      {pending > 0 && (
        <span>
          <span>{pending}</span> <span>covers loading</span>
        </span>
      )}
      <button
        type="button"
        className="catalog-cover-toggle"
        aria-pressed="true"
        onClick={() => setCatalogCovers(false)}
      >
        Stop loading covers
      </button>
    </span>
  );
}
