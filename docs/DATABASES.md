# Databases

Administrators download two optional databases under Settings → Databases. Hermes looks for new
versions only when this page is opened, and restarts by itself after a download.

| Database | Contents | Stored in |
|---|---|---|
| Comic catalog | Series, issues, credits, characters, summaries, reprints and realities of English and German comics | `HERMES_METADATA_DB`, by default `hermes-metadata.db` next to the library database |
| Reading lists | Community reading orders | `HERMES_CATALOG_DIR`, by default `reading-lists` next to the library database |

## Metadata

Comics without `ComicInfo.xml` that were identified by their cover get their metadata from the
catalog. Translated issues are often listed without credits; missing fields are then taken from the
original issues inside, so summaries can be English. Manual changes always win.

## Metron (optional)

With a [Metron](https://metron.cloud/) login (Settings → Integrations or `HERMES_METRON_ENABLED=1` and
`HERMES_METRON_API_TOKEN`) Hermes asks once for every original issue in the library, first by its
Grand Comics Database number, then by series, start year and number. The answers fill empty fields
such as teams, story arcs and summaries. Metron allows 20 requests per minute, so 750 issues take
about two and a half hours. Unknown issues are asked for again after three months.

## Chronology

The chronology of a continuity follows reading lists that are ordered by story, for example the
master reading orders of Comic Book Reading Orders and the Complete Marvel Reading Order. The table
is in `backend/internal/lore/story_orders.go`. These lists tell the order, not fictional dates.

## Publishing a new catalog

The catalog is built from the SQLite dump of the [Grand Comics Database](https://www.comics.org/download/)
(free account, the download needs a browser) and published in the release `catalog`:

```
python tools/gcd-to-hermes.py current.zip hermes-metadata.db
python tools/publish-catalog.py hermes-metadata.db
```

The data is licensed CC BY-SA 4.0 by the Grand Comics Database.
