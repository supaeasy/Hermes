import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useDragScroll } from "../hooks/useDragScroll";
import type { ChronologyArc, ChronologyNode } from "../lib/universeApi";
import { ARC_COLORS, formatFictionalYear, ownedSeries } from "../lib/chronologyLayout";
import ChronologyArcs from "./ChronologyArcs";
import { translate } from "../i18n/language";

/** Horizontal distance between stations and vertical between lines. */
const STEP = 26;
const LANE = 44;
const TOP = 36;
const OTHER = "";

const COLORS = ["#ed4665", "#528dff", "#f5c344", "#6bd69c", "#b98cff", "#ff9a52", "#39baff", "#e7699c"];

type Station = {
  x: number;
  lane: number;
  nodes: ChronologyNode[];
};

/**
 * Shows a continuity like a transit map: every owned series is a line,
 * its issues are stations in story order, and branches show where the
 * story continues in another series. Series without owned issues share
 * one grey line, and the chosen station opens right below that line.
 * Story arcs link their issues across series.
 */
export default function ChronologyLines({
  nodes,
  arcs,
  activeArc,
  onToggleArc,
  calendar,
  selectedId,
  onSelect,
  children,
}: {
  nodes: ChronologyNode[];
  arcs: ChronologyArc[];
  activeArc: string;
  onToggleArc: (arc: ChronologyArc) => void;
  calendar: string;
  selectedId: string;
  onSelect: (node: ChronologyNode) => void;
  /** Shown between the line of other series and the owned series. */
  children?: ReactNode;
}) {
  const names = useRef<HTMLDivElement>(null);
  const arcButtons = useRef<HTMLDivElement>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const drag = useDragScroll();
  const panel = useRef<HTMLDivElement>(null);
  // Height of the opened station, which moves the owned series down.
  const [gap, setGap] = useState(0);
  const opened = Boolean(children);

  useLayoutEffect(() => {
    const element = panel.current;
    if (!element) {
      setGap(0);
      return;
    }

    const measure = () => setGap(element.offsetHeight);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [opened]);

  const layout = useMemo(() => {
    // Other series share the top line, so branches to them stay short.
    const owned = new Map([...ownedSeries(nodes)].map((name, index) => [name, index + 1]));

    const lanes = [OTHER, ...owned.keys()];
    const stations: Station[] = [];
    const years: { x: number; label: string }[] = [];
    const stationOf = new Map<string, Station>();
    let lastYear = "";

    for (const node of nodes) {
      const lane = owned.get(node.seriesName) ?? 0;
      const last = stations[stations.length - 1];
      let station: Station;

      // Runs of other series become one station.
      if (last && lane === 0 && last.lane === 0) {
        station = last;
        station.nodes.push(node);
      } else {
        station = { x: stations.length * STEP + STEP, lane, nodes: [node] };
        stations.push(station);
      }

      stationOf.set(node.id, station);

      const year = node.fictionalStartYear !== null
        ? formatFictionalYear(node.fictionalStartYear, calendar)
        : "";
      const previous = years[years.length - 1];
      // Labels need room; a year shown late is still the right year.
      if (year && year !== lastYear && (!previous || station.x - previous.x > 56)) {
        years.push({ x: station.x, label: year });
        lastYear = year;
      }
    }

    return { lanes, stations, years, stationOf };
  }, [nodes, calendar]);

  const { lanes, stations, years, stationOf } = layout;
  const y = (lane: number) => TOP + lane * LANE + LANE / 2 + (lane > 0 ? gap : 0);
  const width = stations.length * STEP + STEP * 2;
  const height = TOP + lanes.length * LANE + gap;

  const start = arcs
    .find(arc => arc.name === activeArc)
    ?.placements.map(id => stationOf.get(id))
    .reduce((first, station) => (station && (!first || station.x < first.x) ? station : first), undefined);
  const startX = start?.x;
  const startLane = start?.lane;

  // Shows where the chosen arc begins, once that part is loaded. Effects
  // run again when the page is shown again, which must not move it.
  const shownArc = useRef("");
  useEffect(() => {
    const view = scroller.current;
    const shown = `${activeArc}/${startX}/${startLane}`;
    if (!view || shownArc.current === shown) return;

    shownArc.current = shown;
    if (startX === undefined || startLane === undefined) return;

    const behavior = matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
    names.current?.children[startLane]?.scrollIntoView({ block: "center", inline: "nearest", behavior });
    view.scrollTo({ left: startX - view.clientWidth / 4, behavior });
  }, [activeArc, startX, startLane]);

  // Stepping to an earlier or later issue may leave the visible part.
  const selectedX = stationOf.get(selectedId)?.x;
  const selectedLane = stationOf.get(selectedId)?.lane;
  useEffect(() => {
    const view = scroller.current;
    if (!view || selectedX === undefined || selectedLane === undefined) return;

    if (selectedX < view.scrollLeft || selectedX > view.scrollLeft + view.clientWidth) {
      view.scrollTo({ left: selectedX - view.clientWidth / 2 });
    }

    // The issues at a point of other series open below the first line.
    if (selectedLane > 0) names.current?.children[selectedLane]?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [selectedX, selectedLane]);

  const curve = (a: Station, b: Station) => {
    const middle = (a.x + b.x) / 2;
    return `M${a.x},${y(a.lane)} C${middle},${y(a.lane)} ${middle},${y(b.lane)} ${b.x},${y(b.lane)}`;
  };

  // Many arcs scroll inside their box, so the chosen one may be hidden.
  const chooseLine = (arc: ChronologyArc, index: number) => {
    onToggleArc(arc);
    const box = arcButtons.current;
    const button = box?.querySelectorAll("button")[index];
    if (box && button) box.scrollTop = button.offsetTop - (box.clientHeight - button.offsetHeight) / 2;
  };

  const arcLines = arcs.map(arc => {
    const points = arc.placements
      .map(id => stationOf.get(id))
      .filter((station): station is Station => Boolean(station));
    return points.slice(1).map((station, at) => curve(points[at], station)).join(" ");
  });

  return (
    <div className="chronology-lines">
      <ChronologyArcs ref={arcButtons} arcs={arcs} active={activeArc} onToggle={onToggleArc} />

      <div className="chronology-lines-frame">
        <div className="chronology-lines-names" ref={names} style={{ paddingTop: TOP, height }}>
          {lanes.map((lane, index) => (
            <div
              key={lane || "other"}
              style={{
                height: LANE,
                marginBottom: lane ? 0 : gap,
                color: lane ? COLORS[index % COLORS.length] : undefined,
              }}
            >
              {lane ? <span translate="no">{lane}</span> : <span>Other series</span>}
            </div>
          ))}
        </div>

        <div className="chronology-lines-scroll" ref={scroller} {...drag}>
          <svg width={width} height={height} role="img" aria-label="Story lines">
            {years.map(year => (
              <text key={`${year.x}-${year.label}`} x={year.x} y={16} className="chronology-lines-year">
                {year.label}
              </text>
            ))}

            {lanes.map((lane, index) => {
              const own = stations.filter(station => station.lane === index);
              if (own.length === 0) return null;
              return (
                <line
                  key={lane || "other"}
                  x1={own[0].x}
                  x2={own[own.length - 1].x}
                  y1={y(index)}
                  y2={y(index)}
                  stroke={lane ? COLORS[index % COLORS.length] : "#55536a"}
                  strokeWidth={lane ? 4 : 2}
                  strokeOpacity={0.55}
                />
              );
            })}

            {stations.slice(1).map((station, index) => {
              const previous = stations[index];
              return previous.lane === station.lane ? null : (
                <path
                  key={station.x}
                  d={curve(previous, station)}
                  className={`chronology-lines-branch${previous.lane && station.lane ? "" : " chronology-lines-aside"}`}
                />
              );
            })}

            {/* Wide invisible lines are easier to hit. They lie below all
                visible ones, so a visible line always gets its own click. */}
            {arcs.map((arc, index) => (
              <path
                key={arc.name}
                d={arcLines[index]}
                className="chronology-lines-arc"
                stroke="transparent"
                strokeWidth={14}
                onClick={() => chooseLine(arc, index)}
              >
                <title translate="no">{arc.name}</title>
              </path>
            ))}

            {arcs.map((arc, index) => {
              const active = activeArc === arc.name;
              return (
                <path
                  key={arc.name}
                  d={arcLines[index]}
                  className="chronology-lines-arc"
                  opacity={activeArc && !active ? 0.12 : active ? 1 : 0.5}
                  stroke={ARC_COLORS[index % ARC_COLORS.length]}
                  strokeWidth={active ? 4 : 2.5}
                  onClick={() => chooseLine(arc, index)}
                >
                  <title translate="no">{arc.name}</title>
                </path>
              );
            })}

            {stations.map(station => {
              const node = station.nodes[0];
              const owned = station.nodes.some(item => item.bookId);
              const read = station.nodes.every(item => item.completed);
              const other = station.lane === 0;
              const selected = station.nodes.some(item => item.id === selectedId);
              const color = other ? "#8d8aa3" : COLORS[station.lane % COLORS.length];
              const label = (station.nodes.length > 1
                ? `${node.title} … ${station.nodes[station.nodes.length - 1].title} (${station.nodes.length})`
                : node.title) + (read ? ` (${translate("Completed")})` : "");
              return (
                <g
                  key={station.x}
                  className="chronology-lines-station"
                  onClick={() => onSelect(node)}
                  role="button"
                  aria-label={label}
                >
                  <title translate="no">{label}</title>
                  <circle
                    cx={station.x}
                    cy={y(station.lane)}
                    r={selected ? 8 : other ? 4 : read ? 7 : 6}
                    fill={owned ? color : "#16161c"}
                    stroke={color}
                    strokeWidth={selected ? 3 : 2}
                  />
                  {read && (
                    <path
                      className="chronology-lines-read"
                      d={`M${station.x - 3.5},${y(station.lane) + 0.5} l2.5,2.5 l4.5,-5`}
                    />
                  )}
                  {station.nodes.length > 1 && (
                    <text x={station.x} y={y(station.lane) + 16} className="chronology-lines-count">
                      {station.nodes.length}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>
        </div>

        {opened && (
          <div className="chronology-lines-panel" ref={panel} style={{ top: TOP + LANE }}>
            {children}
          </div>
        )}
      </div>
    </div>
  );
}
