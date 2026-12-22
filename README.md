<div align="center">

# ⚡ H E R M E S


**Your collection. Infinite worlds.**

[**v0.6.0 — The Multiverse Update**](RELEASE-v0.6.0.md)

A fast, self-hosted comic and manga library built for your own hardware.

*Fork of [Olivierleone/Hermes](https://github.com/Olivierleone/Hermes) with [cover recognition](docs/COVER-RECOGNITION.md)
for German and English comics. Docker image: [supaeasy/hermes-docker](https://github.com/supaeasy/hermes-docker).*

![Version](https://img.shields.io/badge/HERMES-v0.18.0-F5C344?style=for-the-badge&labelColor=17171B)
![Go](https://img.shields.io/badge/Go-Backend-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=17171B)
![React](https://img.shields.io/badge/React-Frontend-61DAFB?style=for-the-badge&logo=react&labelColor=17171B)
![SQLite](https://img.shields.io/badge/SQLite-Database-003B57?style=for-the-badge&logo=sqlite&logoColor=white&labelColor=17171B)

![Self hosted](https://img.shields.io/badge/Self--hosted-Local-F5C344?style=flat-square)
![Frontend tests](https://img.shields.io/badge/Frontend_tests-183%2F183-2EA043?style=flat-square)
![v0.5.0 HTTP benchmark](https://img.shields.io/badge/v0.5.0_HTTP_benchmark-219%2F219-2EA043?style=flat-square)

[Features](#features) · [Screenshots](#screenshots) · [Performance](#performance) · [Getting started](#getting-started) · [Configuration](#configuration) · [Release notes](RELEASE-v0.6.0.md)

<img src="docs/screenshots/library.webp" alt="Hermes black-and-gold library with comic covers and search filters" width="100%">

*No subscription. No ads. No required cloud account.*

</div>

---

Hermes started with a simple problem: opening a comic stored on a NAS should not require waiting for the entire archive to be extracted. From a small manga volume to a multi-gigabyte omnibus, Hermes is designed to spend its time displaying pages, not preparing files you may never read.

Built with Go, SQLite, React and TypeScript, Hermes works with existing media directories and is designed with mechanical hard drives in mind.

## At a glance

| Standalone Linux binary (RC4) | Server RSS (RC3) | Sampled page requests (RC3) | Frontend tests |
| :---: | :---: | :---: | :---: |
| **23.87 MiB** | **53.2 MiB** | **2.01–60.89 ms** | **183/183** |

Short NAS session; excludes browser and separate OCR processes. These are observations, not minimum hardware requirements.

### Historical v0.5.0 archive benchmarks

| Small CBR opening | Large CBR opening | Startup RSS | Persistent RAR indexes |
| :---: | :---: | :---: | :---: |
| **10.87 ms** | **74.71 ms** | **28.13 MiB** | **97.50%** |
| Metadata + first page | 3.09 GiB, metadata + first page | Backend process | 1,091 of 1,119 CBR-named files |

Measured on the development NAS; not guaranteed cold-storage or browser-render latency.

## Screenshots

### Your collection, organized

The library above brings comics and manga together with cover browsing, search, format filters and reading progress.

### Reading Universe

Explore franchises, connected stories and alternate realities across your collection.

![Reading Universe dashboard](docs/screenshots/universes.webp)

### Multiverse Atlas

Explore alternate realities through an interactive planetary atlas, with decorative worlds, reality descriptions and associated characters. Planet positions are illustrative, not claims of canonical relationships.

![Multiverse Atlas](docs/screenshots/multiverse.webp)

### Interactive chronology

Explore the redesigned cinematic timeline with expandable branches, a minimap, timeline backgrounds and story inspection. Jump into matched collected editions where available. Unverified issue locations remain explicitly unverified.

![Cinematic branching chronology](docs/screenshots/chronology.webp)

### Your private universe

Administrator and reader accounts protect the library and keep progress and preferences separate. The optional login mosaic uses covers remembered on the current browser; disable and forget it on shared devices.

![Hermes login screen](docs/screenshots/login.webp)

### Original-quality reading

Read directly from CBZ and CBR archives and PDF files with flexible page layouts, zoom, fullscreen and saved progress.

![Hermes reader displaying a Spider-Man 2099 cover](docs/screenshots/reader.webp)

### Make Hermes your own

Choose from built-in themes, including the classic black-and-gold Hermes appearance, dark OLED-friendly palettes and vintage comic styling.

![Hermes appearance settings and theme gallery](docs/screenshots/themes.webp)

| Comic Paper | Cyberpunk |
| :---: | :---: |
| <img src="docs/screenshots/theme-comic-paper.webp" alt="Comic Paper theme" width="100%"> | <img src="docs/screenshots/theme-cyberpunk.webp" alt="Cyberpunk theme" width="100%"> |

Screenshots show a development library. Comic artwork belongs to its respective rights holders; no comic archives or private metadata databases are distributed with Hermes.

---

## Features

Explore **[The Multiverse Update (v0.6.0)](RELEASE-v0.6.0.md)** for the complete list of changes and technical details.

### 📚 Library & reading

- Separate or combined comic and manga libraries, with search, filters and incremental scans.
- Read CBZ and CBR archives directly, including multi-gigabyte omnibuses.
- Use Hermes in English or German (Settings → Appearance) and filter the library by the language of the comics. Texts of new components need an entry in `frontend/src/i18n/german.ts`; a test finds missing ones.
- Read PDF files like comics: covers, progress, cover recognition and reading orders included. Needs `pdfinfo` and `pdftoppm` from [Poppler](https://poppler.freedesktop.org/) on the `PATH` (included in the Docker image).
- Single-page, double-page and vertical layouts, with manga reading direction, zoom and fullscreen.
- Smooth page transitions, nearby-page prefetching, saved progress and Continue Reading.

### 🌌 Multiverse & timelines

- Interactive planetary atlas for franchises and alternate realities.
- Cinematic branching timelines with a minimap and connected stories.
- Curated and automatically generated reading orders, plus personal reading journeys.
- Individual issue and collected edition navigation where locations are verified.

### 🎨 Accounts & personalization

- Administrator and reader accounts with separate progress and preferences.
- Custom avatars, optional browser-local login cover mosaics and responsive navigation.
- OLED-friendly, vintage and other built-in themes, plus custom franchise and series artwork.
- Automatic cover generation with reader priority and pause, resume and retry controls.

### 🧩 Metadata & integrations

- Offline metadata, synopses, manual editing and custom timelines.
- [Cover recognition](docs/COVER-RECOGNITION.md) with covers from the Grand Comics Database (German and English editions).
- Original issues of translated comics and collections, found automatically or entered under **Edit metadata → Originals**, such as `Spawn (1992) #1-2`.
- [Organizing](docs/ORGANIZING.md): identified comics are sorted into `Library/`, originals kept in `processed/`.
- Optional Metron integration with encrypted stored credentials.
- Experimental, resumable omnibus recognition using native image analysis and optional OCR.

### ⚡ Performance & architecture

- On-demand original page delivery without permanent extraction or conversion.
- Persistent RAR indexes, shared archive metadata, bounded caching and decoder fallback.
- Hardened ZIP/RAR access, including ZIP64 compatibility, with reading prioritized over background work.
- Standalone Go server with the frontend embedded; no separate frontend service required.

For technical details, see [Performance](PERFORMANCE.md), [Architecture](ARCHITECTURE.md) and the [v0.6.0 release notes](RELEASE-v0.6.0.md).

<details>
<summary><b>Archive engine and cover generation details</b></summary>

- Persistent RAR indexing avoids repeated header traversal for compatible single-volume, non-solid, unencrypted archives.
- Incremental index preparation includes persistent retry tracking; shared indexes support page-order and metadata inspection.
- Independent archive initialization reduces blocking between readers, and atomic cache publication protects disposable index metadata.
- Decoder checksum verification is retained; unsupported indexes use the original decoder path.
- Recently visited library queries are cached in memory; existing archives remain in place.
- Missing visible covers are prioritized. Covers are generated at up to 600 pixels wide using Lanczos resizing and JPEG quality 95.
- Optional libjpeg-turbo decoding is supported, with native Go decoding as the default and fallback.

</details>

---

## Performance

### v0.6.0 — standalone release candidates

| Measurement | Observed result |
| --- | ---: |
| RC4 Linux x86-64 executable | 23.87 MiB |
| RC3 resident memory snapshot | 53.2 MiB |
| RC3 observed peak RSS | 84.1 MiB |
| RC3 swap | 0 MiB |
| RC3 sampled page delivery | 2.01–60.89 ms |
| Frontend tests | 183/183 |

RC3 measurements are from a short NAS session, exclude browser and OCR memory, and do not establish minimum hardware requirements. Historical benchmarks below are retained for comparison, not directly comparable workloads.


### v0.6.0 — recognition and consolidation

| Improvement | Observed result |
| --- | ---: |
| Native scan, 899-page CBZ, 1 vs. 8 workers | 71.487 → 14.013 s (5.10×) |
| Synthetic native feature extraction, 100 pages | ~233 → 98.51 ms (2.37×) |
| Synthetic feature allocation count | ~3.94 million → 4,658 (99.88% fewer) |
| Decorative public assets during consolidation | 7.38 → 2.07 MiB (~71.95% reduction) |

The scanning and feature benchmarks were measured on the development desktop, not the NAS; they do not measure end-to-end OCR or reader latency. One worker remains the default. Experimental recognition results, benchmark caveats and security changes are documented in [The Multiverse Update release notes](RELEASE-v0.6.0.md).

### v0.5.0 — archive engine

| Operation | Observed latency |
| --- | ---: |
| Small CBR index creation | **0.720 ms** |
| Small CBR index restoration | **0.679 ms** |
| 3.09 GiB CBR index restoration | **10.867 ms** |
| Small CBR metadata + first page | **10.866 ms** |
| 3.09 GiB CBR metadata + first page | **74.705 ms** |
| 3.01 GiB CBZ metadata + first page | **30.406 ms** |

The final HTTP benchmark completed 39/39 requests. A mixed-reader benchmark completed 180/180 requests across large CBR, small CBR and large CBZ archives. Persistent indexes covered 1,091 of 1,119 CBR-named archives, using approximately 53 MiB of storage. Index restoration avoids expensive repeated header traversal; warm ordinary scans can still be faster than restoration.

<details>
<summary><b>Concurrent reader benchmark</b></summary>

| Archive | Sequential mean | Three concurrent readers mean |
| --- | ---: | ---: |
| Large CBR | 85.61 ms | 96.03 ms |
| Small CBR | 7.90 ms | 13.74 ms |
| Large CBZ | 36.19 ms | 40.78 ms |

The archives were already open. These measurements test concurrent page delivery, not cold initialization.

</details>

See [v0.5.0 release notes](RELEASE-v0.5.0.md) for the complete benchmark methodology, validation and engine changes.

### Historical v0.4.0 benchmarks

Hermes is developed and tested on a NAS with mechanical hard drives. An SSD is not required to use the reader or generate covers.

The following measurements were recorded during v0.4.0 development on a UGREEN NAS with an Intel Pentium Gold 8505, six logical CPUs and approximately 31 GiB of RAM. Media, database and cover storage were on HDDs.

| Operation | Observed result |
| --- | ---: |
| Incremental scan of 1,959 unchanged comics | 28 ms |
| Fresh generation of 374 manga covers | 19 seconds |
| Manga cover generation throughput | 19.68 covers/s |
| Manga covers successfully generated | 374 / 374 |
| Full comic cover generation benchmark | 1,959 of 1,960 completed in approximately 158 seconds |
| Sequential page requests, 5.25 GiB CBZ, idle server | 19.54 ms average |
| Sequential page requests with six background workers enabled | 26.11 ms average |
| Server process RSS during six-worker cover generation | Approximately 88.5 MiB |

The comic cover benchmark encountered one archive that could not be read. The subsequent manga import completed without a failed cover job. The manga benchmark used six background workers and the optional Turbo JPEG decoder; its elapsed time is measured from the first job's start to the last job's completion, using whole-second timestamps.

Page timings are local HTTP measurements, not browser click-to-render timings. The two reader runs used different pacing, and reader priority intentionally defers new background work. The RSS measurement is a single process snapshot and excludes separate decoder subprocesses. Operating-system caches were not flushed. These figures describe observed workloads, not guaranteed performance on every collection or machine.

Archive structure matters too. CBZ and non-solid CBR files generally allow more direct page access, whereas solid RAR archives may require sequential decompression. Hermes does not extract an entire archive to a permanent directory just to display a page.

## Getting started

See the [installation guide](INSTALL.md) for setup, configuration and backups. Fresh-install testing of the downloadable package is deferred.

Hermes v0.6.0 supports a standalone executable with the production web interface embedded. Node.js is required to build the frontend, not to run the resulting server.

Before starting, follow [Authentication and accounts](docs/AUTHENTICATION.md) to back up an existing database, create the first administrator locally and configure the exact public origin. HTTPS is the default; explicit private-network HTTP is available for trusted LANs only.

### Build the standalone server (Linux)

```sh
(cd frontend && npm ci && npm run build)
mkdir -p backend/cmd/library/webdist
# Clear only generated webdist assets before copying the fresh build.
find backend/cmd/library/webdist -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +
cp -a frontend/dist/. backend/cmd/library/webdist/
(cd backend && CGO_ENABLED=0 go build -tags hermes_web -trimpath -o hermes-server ./cmd/library)
(cd backend && CGO_ENABLED=0 go build -trimpath -o hermes-admin ./cmd/admin)
```

Use a clean generated `webdist` directory and verify no user artwork is present in the frontend build. See the authentication guide for setup and startup configuration.

### Separate development frontend

The following instructions are for development, not public deployment. Configure authentication and the exact development origin before starting either process.

### Requirements

- Go, using the version required by `backend/go.mod`.
- Node.js and npm (development has been tested with Node.js 22).
- A directory containing CBZ, CBR or PDF files, readable by the backend process.
- Writable locations for the SQLite database and cover cache.

SQLite is provided through a pure-Go driver. A separate database server is not required. The optional Turbo JPEG decoder is not required for normal operation.

### 1. Build and start the backend

From the repository root, on Linux:

```sh
cd backend
go build -o hermes-server ./cmd/library
export HERMES_PUBLIC_ORIGIN=http://127.0.0.1:5173 HERMES_DEV_HTTP=1
mkdir -p ./data ./cache

HERMES_ADDR=127.0.0.1:8099 \
HERMES_ALLOWED_ROOTS=/path/to/comics:/path/to/manga \
HERMES_CACHE_DIR="$PWD/cache" \
./hermes-server "$PWD/data/hermes.db"
```

Replace the example media paths with existing absolute directories on the machine running Hermes. The database schema is initialized automatically; first administrator setup is a separate required step.

On Windows, using PowerShell:

```powershell
cd backend
go build -o hermes-server.exe ./cmd/library
New-Item -ItemType Directory -Force data, cache | Out-Null

$env:HERMES_PUBLIC_ORIGIN = "http://127.0.0.1:5173"
$env:HERMES_DEV_HTTP = "1"
$env:HERMES_ADDR = "127.0.0.1:8099"
$env:HERMES_ALLOWED_ROOTS = "D:\Comics;D:\Manga"
$env:HERMES_CACHE_DIR = "$PWD\cache"
.\hermes-server.exe "$PWD\data\hermes.db"
```

### 2. Start the web interface

Open another terminal from the repository root:

```sh
cd frontend
npm ci
npm run dev
```

Open the local URL printed by Vite (normally `http://localhost:5173`) in your browser. The development frontend proxies API requests to the backend at `http://localhost:8099` by default.

If the backend is running on another trusted machine, set `HERMES_BACKEND_URL` before starting Vite. For example:

```sh
HERMES_BACKEND_URL=http://nas-hostname:8099 npm run dev
```

In PowerShell:

```powershell
$env:HERMES_BACKEND_URL = "http://nas-hostname:8099"
npm.cmd run dev
```

A remote backend must listen on a reachable private interface, and access should be restricted to trusted clients.

### 3. Configure your libraries

1. Open **Settings → Libraries**.
2. Configure the default Comics library with the absolute comics directory on the backend machine.
3. Scan the library.
4. Add any additional libraries, choose their types and scan them individually.
5. Open **Settings → Cover Generation** to monitor background work.

The media paths are server-side paths, not paths on the computer running the browser. Each library must have a distinct, approved root directory. Overlapping roots are rejected, and a configured root cannot currently be relocated through the interface.

## Configuration

Backend configuration is provided through environment variables. The SQLite database filename is passed as the server's command-line argument.

| Variable | Default | Purpose |
| --- | --- | --- |
| `HERMES_ADDR` | `0.0.0.0:8099` | HTTP listen address. Set explicitly to a private interface or loopback. |
| `HERMES_ALLOWED_ROOTS` | None | Approved media roots. Separate paths with `:` on Linux or `;` on Windows. Required for library configuration and scanning. |
| `HERMES_CACHE_DIR` | Temporary Hermes cache directory | Cover cache location. Set an explicit persistent directory for regular use. |
| `HERMES_RAR_INDEX_DIR` | Unset (persistent indexing disabled) | Optional persistent RAR index directory; use a private directory owned by the backend user (mode `0700` on Linux). |
| `HERMES_BACKGROUND_WORKERS` | `2` | Background generation workers, from 1 to 8. |
| `HERMES_COVER_WORKERS` | `4` | Maximum concurrent thumbnail generation operations, from 1 to 8. |
| `HERMES_COVER_DECODER` | Native Go decoder | Set to `turbo` to opt into the external JPEG decoder. |

The frontend development server also accepts `HERMES_BACKEND_URL` (default `http://localhost:8099`).

Two background workers are a sensible starting point. Increase the count gradually on more capable hardware. Higher concurrency is not necessarily faster on a busy mechanical disk.

For Turbo JPEG decoding, `djpeg` must be available on the backend machine's `PATH` with the supported options. Hermes falls back to the native decoder when the optional decoder cannot process an image. Cover dimensions and output quality settings remain the same.

## Security and storage

**Hermes v0.6.0 requires authentication and supports administrator/reader accounts.** Follow [local administrator setup and HTTPS configuration](docs/AUTHENTICATION.md) before using it. Keep access restricted; HTTPS reverse-proxy configurations require independent validation. The v0.5.0 release had no built-in authentication. Explicitly configure the backend listen address and protect it behind the intended HTTPS boundary.

Run the backend as an unprivileged user. Give it read access to your media and write access only to the database and cache locations it needs. Library root validation is an additional safeguard, not a substitute for operating-system permissions or trusted filesystem ownership.

Keep the database on persistent storage. It contains reading progress, registered libraries and generation jobs. Use a consistent SQLite backup before upgrading, and do not run multiple server instances against the same database. Cover files can be regenerated from the source archives if needed. Persistent RAR indexes and retry records are disposable cache metadata; interrupted writes may require rebuilding them. Do not treat them as database backups.

## Development

```text
backend/
  cmd/library/       HTTP library server
  cmd/covers/        Standalone cover generation utility
  internal/api/      HTTP endpoints
  internal/archive/  CBZ, CBR and PDF access
  internal/cache/    Archive cache
  internal/database/ SQLite metadata and job persistence
  internal/scanner/  Library discovery
  internal/thumbnail/ Cover decoding and generation
  internal/coverqueue/ Background generation and scheduling
  internal/metadataqueue/ Background metadata and RAR indexing
  third_party/rardecode/ Local RAR decoder extension

frontend/
  src/components/    Reusable interface components
  src/pages/         Library, settings and reader views
  src/hooks/         React hooks
  src/lib/           API client and shared utilities
```

Run backend tests and static checks:

```sh
cd backend
go test ./... -count=1
go vet ./...
```

Run frontend checks:

```sh
cd frontend
npm ci
npm run test
npx tsc --noEmit
npm run build
```

### v0.5.0 validation

| Check | Result |
| --- | --- |
| Frontend tests | 153/153 |
| Backend and local decoder regression | Passed |
| Final HTTP and mixed-reader benchmarks | 219/219 |
| Sampled page SHA-256 comparisons | 102/102 |
| Database integrity checks | 11/11 |
| npm audit and govulncheck | No vulnerabilities reported |
| Browser smoke test | User-confirmed pass |

Dependency scans are not comprehensive security assessments. The race detector was not run in the final Windows regression environment. The development backend was deployed and validated on Linux x86-64; production deployment is separate.

Changes should preserve reading progress, archive integrity and responsive page delivery. Performance changes should be measured against comparable workloads before making speed claims. Keep platform-specific filesystem behavior in mind, and document new public functions and non-obvious implementation choices.

## Current limitations

Hermes is a young project. The following are not implemented or not yet offered as supported release features:

- EPUB reading; text selection, search and links in PDF files.
- Complete ComicInfo.xml metadata integration and exhaustive chronology coverage.
- Persistent indexing for all RAR variants (solid, encrypted and multivolume archives may require fallback).
- Automatic deletion of stale persistent indexes.
- Official container installation or native mobile application.
- Automatic library watching and server-side translation.
- Dedicated low-end hardware and Linux OCR validation; fresh-install package testing.
- Experimental omnibus recognition requires review; inferred issue boundaries are not guaranteed.

## Roadmap

Series grouping, metadata and universe organization have expanded in v0.5.0. Authentication and standalone deployment are now available; broader deployment validation remains a goal. Reader improvements, OPDS support, mobile web usability and optional translation are longer-term goals.

The order may change as the project develops. The goal remains the same: a reader that is quick to open, comfortable to use and practical to host on ordinary hardware.

## Project philosophy

Hermes is intended to remain free and open source. Core features should not require a paid tier, external account or mandatory cloud service. Optional acceleration should improve the experience without making specialized hardware a requirement.


## Third-party software

Hermes includes a modified local copy of [rardecode v2.4.5](https://github.com/nwaples/rardecode). See its [original license](backend/third_party/rardecode/LICENSE) and [Hermes modifications](backend/third_party/rardecode/HERMES.md). Binary distributions must include applicable third-party notices.

---

<div align="center">

**⚡ H E R M E S**

Built for speed. Designed for readers.

Independent. Free. Self-hosted.

</div>
