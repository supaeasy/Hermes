import type { ReactNode, Ref } from "react";
import type { ChronologyArc } from "../lib/universeApi";
import { ARC_COLORS } from "../lib/chronologyLayout";

/** Story arcs of a timeline as buttons. A chosen arc greys out the others. */
export default function ChronologyArcs({ arcs, active, onToggle, ref, children }: {
  arcs: ChronologyArc[];
  active: string;
  onToggle: (arc: ChronologyArc) => void;
  ref?: Ref<HTMLDivElement>;
  /** A note next to the buttons. */
  children?: ReactNode;
}) {
  if (arcs.length === 0) return null;

  return (
    <div ref={ref} className={`chronology-lines-arcs${active ? " has-active" : ""}`} role="group" aria-label="Story arcs">
      <span>Story arcs</span>
      {arcs.map((arc, index) => (
        <button
          key={arc.name}
          type="button"
          aria-pressed={active === arc.name}
          style={{ borderColor: ARC_COLORS[index % ARC_COLORS.length] }}
          onClick={() => onToggle(arc)}
          translate="no"
        >
          {arc.name}
        </button>
      ))}
      {children}
    </div>
  );
}
