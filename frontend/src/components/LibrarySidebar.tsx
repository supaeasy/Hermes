import type { Library } from "../lib/api";

/**
 * Properties for the registered library navigation component.
 */
type Props = {
  libraries: Library[];
  selectedLibraryId: string;
  loading: boolean;
  error: string;
  onSelect: (libraryId: string) => void;
  onRetry: () => void;
};

/**
 * Displays registered libraries, their available book counts,
 * the active selection and library discovery feedback.
 *
 * Library registration and scanning are managed separately.
 *
 * @param props - Library data and navigation callbacks.
 */
export default function LibrarySidebar({
  libraries,
  selectedLibraryId,
  loading,
  error,
  onSelect,
  onRetry,
}: Props) {
  return (
    <nav
      className="registered-libraries"
      aria-label="Your libraries"
    >
      <div className="sidebar-label">
        YOUR LIBRARIES
      </div>

      {loading && (
        <div className="sidebar-library-message" role="status">
          Loading libraries...
        </div>
      )}

      {error && (
        <div className="sidebar-library-message" role="alert">
          <div>{error}</div>

          <button
            type="button"
            className="sidebar-link"
            onClick={onRetry}
          >
            Retry
          </button>
        </div>
      )}

      {!loading && !error && libraries.length === 0 && (
        <div className="sidebar-library-message">
          No libraries configured.
        </div>
      )}

      {libraries.map(library => {
        const active = selectedLibraryId === library.id;

        return (
          <button
            key={library.id}
            type="button"
            className={
              active
                ? "sidebar-active sidebar-library-item"
                : "sidebar-link sidebar-library-item"
            }
            aria-current={active ? "page" : undefined}
            onClick={() => onSelect(library.id)}
            title={library.name}
          >
            <span className="sidebar-library-name" translate="no">
              {library.name}
            </span>

            <span className="sidebar-library-count">
              {library.bookCount.toLocaleString()}
            </span>
          </button>
        );
      })}
    </nav>
  );
}
