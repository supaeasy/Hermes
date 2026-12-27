import { useEffect, useRef, useState, type ReactNode } from "react";
import { pageUrl } from "../lib/api";

/**
 * Book ID, total pages, initial one-based page, zoom and current-page callback.
 */
type Props = {
  bookId: string;
  totalPages: number;
  initialPage: number;
  navigation: {
    page: number;
    sequence: number;
  } | null;
  zoom: number;
  onPageChange: (page: number) => void;
  /** Shown below the last page. */
  children?: ReactNode;
};

/**
 * Renders continuous scrolling with page placeholders and images near the viewport. Observes visibility, retains measured aspect ratios and exposes the loaded page at the viewport center.
 * @param props - Book and scrolling configuration.
 */
export default function VerticalReader({
  bookId,
  totalPages,
  initialPage,
  navigation,
  zoom,
  onPageChange,
  children,
}: Props) {
  const container = useRef<HTMLDivElement>(null);
  const [nearby, setNearby] = useState<Set<number>>(new Set());
  const [sizes, setSizes] = useState<Record<number, number>>({});
  const [failed, setFailed] = useState<Set<number>>(new Set());

  const callback = useRef(onPageChange);
  callback.current = onPageChange;

  const startingPage = useRef(initialPage);
  const pendingNavigation = useRef<number | null>(initialPage);

  /**
   * Aligns a requested page to the top of the vertical viewport.
   *
   * @param page - One-based page identifier.
   */
  function alignPage(page: number) {
    const root = container.current;
    if (!root) return;

    const target = root.querySelector<HTMLElement>(
      `[data-page="${page}"]`
    );

    if (target) {
      root.scrollTop = target.offsetTop;
    }
  }

  // Handle explicit navigation without remounting the reader.
  useEffect(() => {
    if (!navigation) return;

    pendingNavigation.current = navigation.page;
    alignPage(navigation.page);
  }, [navigation]);

  // Correct alignment after estimated image sizes become known.
  useEffect(() => {
    const target = pendingNavigation.current;

    if (target === null) return;

    alignPage(target);

    if (sizes[target]) {
      pendingNavigation.current = null;

      if (!failed.has(target)) {
        callback.current(target);
      }
    }
  }, [sizes, failed, navigation]);

  // Release automatic alignment when the user scrolls manually.
  useEffect(() => {
    const root = container.current;
    if (!root) return;

    /**
     * Allows manual scrolling to take control of page positioning.
     */
    function releaseAlignment() {
      pendingNavigation.current = null;
    }

    root.addEventListener("wheel", releaseAlignment, { passive: true });
    root.addEventListener("touchstart", releaseAlignment, { passive: true });
    root.addEventListener("pointerdown", releaseAlignment);

    return () => {
      root.removeEventListener("wheel", releaseAlignment);
      root.removeEventListener("touchstart", releaseAlignment);
      root.removeEventListener("pointerdown", releaseAlignment);
    };
  }, []);

  useEffect(() => {
    const root = container.current;
    if (!root) return;

    const target = root.querySelector(
      `[data-page="${startingPage.current}"]`
    ) as HTMLElement | null;

    if (target) {
      root.scrollTop = target.offsetTop;
    }

    const observer = new IntersectionObserver(
      entries => {
        setNearby(previous => {
          const next = new Set(previous);

          for (const entry of entries) {
            const page = Number(
              (entry.target as HTMLElement).dataset.page
            );

            if (entry.isIntersecting) {
              next.add(page);
            } else {
              next.delete(page);
            }
          }

          return next;
        });
      },
      {
        root,
        rootMargin: "1200px 0px",
        threshold: 0,
      }
    );

    root.querySelectorAll("[data-page]").forEach(
      element => observer.observe(element)
    );

    let frame = 0;

    /**
     * Finds the page at the viewport center by binary search over page offsets; reports it only when marked loaded.
     */
    function updateProgress() {
      if (!root || pendingNavigation.current !== null) return;

      const center = root.scrollTop + root.clientHeight / 2;

      const elements = root.querySelectorAll(
        '[data-page]'
      );

      let low = 0;
      let high = elements.length - 1;

      while (low <= high) {
        const middle = Math.floor((low + high) / 2);
        const element = elements[middle] as HTMLElement;

        if (center < element.offsetTop) {
          high = middle - 1;
        } else if (
          center >= element.offsetTop + element.offsetHeight
        ) {
          low = middle + 1;
        } else {
          if (element.dataset.loaded === "true") {
            callback.current(Number(element.dataset.page));
          }
          return;
        }
      }
    }

    /**
     * Schedules progress measurement through requestAnimationFrame, replacing any pending frame.
     */
    function onScroll() {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(updateProgress);
    }

    root.addEventListener("scroll", onScroll, { passive: true });
    root.addEventListener("load", onScroll, true);
    onScroll();

    return () => {
      observer.disconnect();
      root.removeEventListener("scroll", onScroll);
      root.removeEventListener("load", onScroll, true);
      cancelAnimationFrame(frame);
    };
  }, [bookId, totalPages]);

  return (
    <div className="vertical-reader" ref={container}>
      {Array.from({ length: totalPages }, (_, index) => {
        const page = index + 1;

        return (
          <div
            key={page}
            data-page={page}
            data-loaded={nearby.has(page) && !!sizes[page] && !failed.has(page)}
            className="vertical-page"
            style={{
              width: `${Math.min(100, zoom)}%`,
              aspectRatio: sizes[page] || 0.67,
            }}
          >
            {nearby.has(page) && !failed.has(page) ? (
              <img
                src={pageUrl(bookId, page)}
                alt={`Page ${page}`}
                decoding="async"
                draggable={false}
                onLoad={event => {
                  const image = event.currentTarget;

                  setSizes(old => ({
                    ...old,
                    [page]: image.naturalWidth / image.naturalHeight,
                  }));
                }}
                onError={() => {
                  setFailed(old => new Set([...old, page]));
                }}
              />
            ) : (
              <div className="vertical-placeholder">
                {failed.has(page) ? (
                  <button onClick={() => {
                    setFailed(old => {
                      const next = new Set(old);
                      next.delete(page);
                      return next;
                    });
                  }}>
                    Retry page {page}
                  </button>
                ) : (
                  `Page ${page}`
                )}
              </div>
            )}
          </div>
        );
      })}
      {children}
    </div>
  );
}
