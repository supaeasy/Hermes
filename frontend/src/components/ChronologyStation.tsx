import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import type { ChronologyNode } from "../lib/universeApi";
import { issueRange, seriesRuns } from "../lib/chronologyLayout";
import { CatalogCoverToggle } from "./CatalogCover";
import ChronologyCard from "./ChronologyCard";

/** Issues listed at first and added per click; some stations hold thousands. */
const ISSUES = 200;

/** All issues behind one station of other series, in story order. */
export default function ChronologyStation({
  nodes,
  selectedId,
  onSelect,
  onShown,
  children,
}: {
  nodes: ChronologyNode[];
  selectedId: string;
  onSelect: (id: string) => void;
  /** Reports how many issues the list holds so far. */
  onShown: (count: number) => void;
  /** Details of the selected issue. */
  children: ReactNode;
}) {
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const [limit, setLimit] = useState(ISSUES);
  const details = useRef<HTMLDivElement>(null);

  const runs = useMemo(() => seriesRuns(nodes), [nodes]);
  const series = useMemo(() => new Set(nodes.map(node => node.seriesName)).size, [nodes]);
  const position = nodes.findIndex(node => node.id === selectedId);
  const selectedRun = runs.find(run => run.some(node => node.id === selectedId))?.[0].id;

  useEffect(() => {
    if (selectedRun) setOpen(previous => new Set(previous).add(selectedRun));
  }, [selectedRun, selectedId]);

  const shown: ChronologyNode[][] = [];
  let count = 0;
  for (const run of runs) {
    if (count >= Math.max(limit, position + 1)) break;
    shown.push(run);
    count += run.length;
  }

  useEffect(() => onShown(count), [count, onShown]);

  const allOpen = shown.every(run => open.has(run[0].id));

  function toggle(id: string, isOpen: boolean) {
    setOpen(previous => {
      if (previous.has(id) === isOpen) return previous;

      const next = new Set(previous);
      if (isOpen) next.add(id);
      else next.delete(id);
      return next;
    });
  }

  function pick(id: string) {
    onSelect(id);
    // Small screens show the details above the list.
    if (matchMedia("(max-width: 900px)").matches) {
      details.current?.scrollIntoView({ block: "start" });
    }
  }

  return (
    <section className="chronology-station" aria-label="Issues at this point">
      <div className="chronology-station-head">
        <div>
          <h3>
            {nodes.length === 1
              ? "1 issue"
              : series === 1
                ? `${nodes.length} issues`
                : `${nodes.length} issues from ${series} series`}
          </h3>
          <p>In story order</p>
        </div>
        <CatalogCoverToggle />
        {shown.length > 1 && (
          <button
            type="button"
            onClick={() => setOpen(new Set(allOpen ? [] : shown.map(run => run[0].id)))}
          >
            {allOpen ? "Collapse all" : "Expand all"}
          </button>
        )}
      </div>

      <div className="chronology-station-body">
        <div>
          {shown.map(run => (
            <details
              key={run[0].id}
              open={open.has(run[0].id)}
              onToggle={event => toggle(run[0].id, event.currentTarget.open)}
            >
              <summary>
                <span translate="no">
                  <strong>{run[0].seriesName || run[0].title}</strong> {issueRange(run)}
                </span>
                <small>{run.length === 1 ? "1 issue" : `${run.length} issues`}</small>
              </summary>
              {open.has(run[0].id) && (
                <div className="chronology-grid">
                  {run.map(node => (
                    <ChronologyCard
                      key={node.id}
                      node={node}
                      selected={node.id === selectedId}
                      onSelect={() => pick(node.id)}
                      caption={[node.issueNumber && `#${node.issueNumber}`, node.publicationYear].filter(Boolean).join(" · ")}
                    />
                  ))}
                </div>
              )}
            </details>
          ))}

          {count < nodes.length && (
            <button type="button" className="chronology-station-more" onClick={() => setLimit(count + ISSUES)}>
              Show more issues
            </button>
          )}
        </div>

        <div className="timeline-inspector-dock" ref={details}>
          {nodes.length > 1 && (
            <div className="chronology-station-steps">
              <button
                type="button"
                disabled={position <= 0}
                onClick={() => onSelect(nodes[position - 1].id)}
              >
                ← Earlier
              </button>
              <button
                type="button"
                disabled={position >= nodes.length - 1}
                onClick={() => onSelect(nodes[position + 1].id)}
              >
                Later →
              </button>
              <small>{`Issue ${position + 1} of ${nodes.length} at this point`}</small>
            </div>
          )}
          {children}
        </div>
      </div>
    </section>
  );
}
