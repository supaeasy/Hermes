# Architecture

One Go server with an embedded React interface and one SQLite database. Comics stay where they are and are read on demand.

## Backend (`backend/`)

- `cmd/library`: the server. `cmd/admin`: creates or recovers the administrator.
- `internal/api`: HTTP endpoints. `auth_http.go` lists what readers may change; everything else needs an administrator.
- `internal/database`: schema, migrations and all queries of the library database.
- `internal/archive`, `internal/cache`, `internal/thumbnail`: pages of CBZ, CBR and PDF files, open archives and covers.
- `internal/librarysecurity`, `internal/securefs`: keep file access inside the approved directories.
- `internal/coverqueue`, `internal/metadataqueue`, `internal/coverid`, `internal/organize`: background work. It waits while somebody reads (`internal/activity`).
- `internal/offline`: the comic catalog, a read-only SQLite file. `internal/catalog`, `internal/lore`, `internal/readinglist`: reading lists and timelines. `internal/downloads` fetches both.
- `internal/omnibus`: [analysis of collections](docs/OMNIBUS-ANALYSIS.md) and the Metron client.
- `third_party/`: changed copies of rardecode and imaging, see the notes inside.

## Frontend (`frontend/src/`)

`pages/` holds the views, `components/` their parts, `lib/` the API clients and logic without React. Texts are English in the code; `i18n/german.ts` translates them.

## Rules that are easy to break

- **The library database has a single connection.** Close rows before the next query, and never query the database inside an open transaction. Settings such as foreign keys belong into the address in `database.Open`, since a canceled query opens a new connection.
- **Files and database change together** only under `database.WithScanLock`.
- **A book ID is a hash of its path.** Moving a file needs `database.MoveBook`, or progress and corrections stay behind.
- **The RAR index** (`HERMES_RAR_INDEX_DIR`) is a disposable cache. It never replaces checksums or the check that the file is unchanged.
- **Nothing entered by hand is overwritten** by recognition, and Hermes never deletes a comic on its own.
