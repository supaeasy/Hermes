import { useEffect, useState } from "react";
import { TIMELINE_FOCUS_EVENT } from "../lib/timelineFocus";
import type { Book } from "../lib/api";
import UniverseDashboard from "./UniverseDashboard";
import ManualTimelinePage from "./ManualTimelinePage";
import "../universe.css";

/** Reader integration for both universe browsing and saved timelines. */
type Props = {
  onOpen: (book: Book) => void;
  refreshKey: number;
};

/** Presents automatic universe discovery and existing saved reading lists. */
export default function ReadingUniversePage(props: Props) {
  const [view, setView] = useState<"explore" | "saved">("explore");

  useEffect(() => {
    const focus = () => setView("explore");
    window.addEventListener(TIMELINE_FOCUS_EVENT, focus);
    return () => window.removeEventListener(TIMELINE_FOCUS_EVENT, focus);
  }, []);

  return (
    <div className="cosmic-root">
      <nav className="cosmic-tabs" aria-label="Reading Universe views">
        <button
          type="button"
          aria-pressed={view === "explore"}
          onClick={() => setView("explore")}
        >
          Explore universes
        </button>

        <button
          type="button"
          aria-pressed={view === "saved"}
          onClick={() => setView("saved")}
        >
          Saved timelines
        </button>
      </nav>

      {view === "explore" ? (
        <UniverseDashboard {...props} />
      ) : (
        <ManualTimelinePage {...props} />
      )}
    </div>
  );
}