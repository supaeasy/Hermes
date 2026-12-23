import { useEffect, useId, useState, type FormEvent } from "react";
import {
  getBookMetadata,
  getSeries,
  type OwnSeries,
  type SeriesSummary,
} from "../lib/api";

type KnownSeries = Pick<SeriesSummary, "name" | "publisher" | "startYear" | "runVolume">;

/** Names a series, such as "Batman Fan Edition (2019)". */
export function seriesLabel(series: Pick<KnownSeries, "name" | "startYear">): string {
  return series.startYear ? `${series.name} (${series.startYear})` : series.name;
}

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

/** Finds the series of the library the entry belongs to, as the server does. */
export function joinedSeries(entry: OwnSeries, known: KnownSeries[]): KnownSeries | undefined {
  return known.find(series =>
    !series.runVolume &&
    same(series.name, entry.series) &&
    same(series.publisher, entry.publisher) &&
    series.startYear === entry.startYear);
}

/** Enters the series of a comic the catalog does not list. */
export default function OwnSeriesForm({ bookId, busy, onSubmit, onBack }: {
  bookId: string;
  busy: boolean;
  onSubmit: (entry: OwnSeries) => void;
  onBack: () => void;
}) {
  const id = useId();
  const [known, setKnown] = useState<KnownSeries[]>([]);
  const [entry, setEntry] = useState<OwnSeries>({ series: "", number: "", publisher: "", startYear: null });

  const change = (changes: Partial<OwnSeries>) => setEntry(current => ({ ...current, ...changes }));

  useEffect(() => {
    const controller = new AbortController();

    // The fields can also be filled in without suggestions.
    getSeries("", "", 500, 0, controller.signal)
      .then(result => setKnown(result.series))
      .catch(() => {});

    getBookMetadata(bookId, controller.signal)
      .then(({ extracted, overrides }) => setEntry(current => current.series ? current : {
        ...current,
        series: overrides.series ?? extracted?.series ?? "",
        number: overrides.number ?? extracted?.number ?? "",
        publisher: overrides.publisher ?? extracted?.publisher ?? "",
      }))
      .catch(() => {});

    return () => controller.abort();
  }, [bookId]);

  function changeSeries(value: string) {
    // A suggestion brings along what tells it from others of that name.
    const chosen = known.find(series => seriesLabel(series) === value);
    change(chosen
      ? { series: chosen.name, publisher: chosen.publisher, startYear: chosen.startYear }
      : { series: value });
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (entry.series.trim()) onSubmit(entry);
  }

  return (
    <form className="own-series" onSubmit={submit}>
      <p>
        For fan editions and other comics the catalog does not list. Comics with the same series,
        publisher and start year belong together. Recognition leaves them alone.
      </p>

      <div className="metadata-fields">
        <div className="metadata-field metadata-field-wide">
          <div className="metadata-field-heading"><label htmlFor={`${id}-series`}>Name of the series</label></div>
          <input
            id={`${id}-series`}
            list={`${id}-known`}
            value={entry.series}
            maxLength={200}
            required
            autoComplete="off"
            onChange={event => changeSeries(event.target.value)}
          />
          <datalist id={`${id}-known`}>
            {[...new Set(known.map(seriesLabel))].map(label => <option key={label} value={label} />)}
          </datalist>
        </div>

        <div className="metadata-field">
          <div className="metadata-field-heading"><label htmlFor={`${id}-number`}>Number (optional)</label></div>
          <input
            id={`${id}-number`}
            value={entry.number}
            maxLength={20}
            onChange={event => change({ number: event.target.value })}
          />
        </div>

        <div className="metadata-field">
          <div className="metadata-field-heading"><label htmlFor={`${id}-year`}>Start year of the series (optional)</label></div>
          <input
            id={`${id}-year`}
            type="number"
            min={1800}
            max={2199}
            value={entry.startYear ?? ""}
            onChange={event => change({ startYear: event.target.value ? Number(event.target.value) : null })}
          />
        </div>

        <div className="metadata-field metadata-field-wide">
          <div className="metadata-field-heading"><label htmlFor={`${id}-publisher`}>Publisher or group (optional)</label></div>
          <input
            id={`${id}-publisher`}
            value={entry.publisher}
            maxLength={200}
            onChange={event => change({ publisher: event.target.value })}
          />
        </div>
      </div>

      {entry.series.trim() && (
        <p role="status">
          <span>{joinedSeries(entry, known) ? "Joins your series:" : "Creates a new series:"}</span>{" "}
          <strong translate="no">{seriesLabel({ name: entry.series.trim(), startYear: entry.startYear })}</strong>
        </p>
      )}

      <div className="version-actions">
        <button type="submit" className="browse-library" disabled={busy || !entry.series.trim()}>
          Save series
        </button>
        <button type="button" disabled={busy} onClick={onBack}>Back to the search</button>
      </div>
    </form>
  );
}
