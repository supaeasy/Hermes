<div align="center">

# ⚡ H E R M E S


**Your collection. Infinite worlds.**

A fast, self-hosted comic and manga library built for your own hardware.

*Fork of [Olivierleone/Hermes](https://github.com/Olivierleone/Hermes) that identifies German and English comics
and places them in their reading orders. Docker image: [supaeasy/hermes-docker](https://github.com/supaeasy/hermes-docker).*

![Version](https://img.shields.io/badge/HERMES-v0.36.2-F5C344?style=for-the-badge&labelColor=17171B)
![Go](https://img.shields.io/badge/Go-Backend-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=17171B)
![React](https://img.shields.io/badge/React-Frontend-61DAFB?style=for-the-badge&logo=react&labelColor=17171B)
![SQLite](https://img.shields.io/badge/SQLite-Database-003B57?style=for-the-badge&logo=sqlite&logoColor=white&labelColor=17171B)

![Self hosted](https://img.shields.io/badge/Self--hosted-Local-F5C344?style=flat-square)
[![CI](https://github.com/supaeasy/Hermes/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/supaeasy/Hermes/actions/workflows/ci.yml)
![v0.5.0 HTTP benchmark](https://img.shields.io/badge/v0.5.0_HTTP_benchmark-219%2F219-2EA043?style=flat-square)

[This fork](#what-this-fork-adds) · [Features](#features) · [Screenshots](#screenshots) · [Performance](#performance) · [Getting started](#getting-started) · [Configuration](#configuration) · [Release notes](https://github.com/supaeasy/Hermes/releases)

<img src="docs/screenshots/library.webp" alt="Hermes black-and-gold library with comic covers and search filters" width="100%">

*No subscription. No ads. No required cloud account.*

</div>

---

Hermes started with a simple problem: opening a comic stored on a NAS should not require waiting for the entire archive to be extracted. From a small manga volume to a multi-gigabyte omnibus, Hermes is designed to spend its time displaying pages, not preparing files you may never read.

Built with Go, SQLite, React and TypeScript, Hermes works with existing media directories and is designed with mechanical hard drives in mind.

## What this fork adds

Based on Hermes v0.6.0. The [release notes](https://github.com/supaeasy/Hermes/releases) list every change.

- **[Cover recognition](docs/COVER-RECOGNITION.md):** compares the first page with covers of the Grand Comics Database and fills in series, number, publisher, year and language. Comics it cannot identify get an intensive check on request, or are assigned by hand from a list of similar issues.
- **Originals inside translations and collections:** a German issue or a trade paperback counts as the American issues it contains, in reading orders, timelines and realities.
- **[Databases](docs/DATABASES.md) from the settings:** the comic catalog and community reading lists are downloaded and updated in Hermes.
- **New timeline:** a grid, and a line map with one line per series, story arcs and all issues behind each point.
- **Story arcs:** comics name their arcs, and each arc lists all its issues, owned or not.
- **Missing issues:** one list of what your series and story arcs lack, with German editions that fill the gaps and ready search terms.
- **Stacks:** several files of the same issue appear as one comic with a choice of versions.
- **Favourites:** every account marks its own comics with a heart and can filter by them.
- **[Organizing](docs/ORGANIZING.md):** identified comics are sorted into folders by publisher and series.
- **PDF files, a German interface and a [Docker image](https://github.com/supaeasy/hermes-docker).**

## Screenshots

### Your collection, organized

The library above brings comics and manga together with cover browsing, search, format filters and reading progress.

### Reading Universe

Explore franchises, connected stories and alternate realities across your collection.

![Reading Universe dashboard](docs/screenshots/universes.webp)

### Multiverse Atlas

Explore alternate realities through an interactive planetary atlas, with decorative worlds, reality descriptions and associated characters. Planet positions are illustrative, not claims of canonical relationships.

![Multiverse Atlas](docs/screenshots/multiverse.webp)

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

The screenshots were taken with v0.6.0 and show a development library. Comic artwork belongs to its respective rights holders; no comic archives or private metadata databases are distributed with Hermes.

---

## Features

### 📚 Library & reading

- Separate or combined comic and manga libraries, with search, filters and incremental scans.
- Read CBZ and CBR archives directly, including multi-gigabyte omnibuses.
- Use Hermes in English or German (Settings → Appearance) and filter the library by the language of the comics. Texts of new components need an entry in `frontend/src/i18n/german.ts`; a test finds missing ones.
- Read PDF files like comics: covers, progress, cover recognition and reading orders included. Needs `pdfinfo` and `pdftoppm` from [Poppler](https://poppler.freedesktop.org/) on the `PATH` (included in the Docker image).
- Single-page, double-page and vertical layouts, with manga reading direction, zoom and fullscreen. Swipe to turn the page. In fullscreen, tap the left or right side to turn the page and the middle to show the controls. After the last page, choose the next comic of the story arc or of the series.
- The home page recommends what to read next: the comics that follow the ones you finished last in their story arc, in the timeline and in their series.
- Hide the sidebar to get more room for your comics.
- Add Hermes to the home screen of an iPad or iPhone to read in fullscreen without the close button that Safari shows (Share, then "Add to Home Screen").
- Smooth page transitions, nearby-page prefetching and saved progress.
- Continue Reading, with buttons to mark comics in progress as read or unread.
- Finishing a translation or a collection also marks the original issues in your library as read.
- Several files of the same issue form a stack: choose the version to read. Administrators can delete the ones not needed, and the page **Duplicates** lists all of them: files with exactly the same content are deleted together, of the others you choose.
- Administrators can delete a comic from its menu.
- The series list can be limited to the series you have started, the last read one first.
- Series pages list the issues that are still missing.
- **Missing issues** lists the gaps of all series and of the story arcs you have begun, the smallest gaps first. For missing original issues it names the German editions that reprint them. Copy a search term, an ISBN or the whole list, or open the term on a search page of your choice (Settings → My Account). Series you do not collect can be hidden. Needs the comic catalog.

### 🌌 Multiverse & timelines

- Interactive planetary atlas for franchises and alternate realities, with a search across all of them.
- Timelines in story order, as a grid of covers or as a line map: one line per owned series, with branches where the story continues in another series. The points of the shared line for all other series open a list of their issues. Drag the line map with the mouse; a click on the line of a story arc highlights it. In both views, buttons above the timeline highlight a story arc and jump to its first issue.
- Story arcs across series (needs [Metron](docs/DATABASES.md#metron-optional)). Selecting an arc jumps to its start.
- Comics name their story arcs on the home page, in the library and on series pages. A click lists all issues of the arc in order, with those you do not own greyed out.
- A click on an entry shows the comic that holds it and what else is in it, opens the comic or its series, and steps to the story before or after it.
- Comics you have read are ticked in the line map.
- **Show in timeline** in the menu of a comic opens the timeline at its entry.
- Published covers for issues you do not own, loaded on request.
- Curated and automatically generated reading orders, plus personal reading journeys.
- Individual issue and collected edition navigation where locations are verified.

### 🎨 Accounts & personalization

- Administrator and reader accounts with separate progress and preferences.
- Custom avatars, optional browser-local login cover mosaics and responsive navigation.
- OLED-friendly, vintage and other built-in themes, plus custom franchise and series artwork.
- Automatic cover generation with reader priority and pause, resume and retry controls.

### 🧩 Metadata & integrations

- Comic catalog and reading lists, downloaded under **Settings → Databases**. See [Databases](docs/DATABASES.md).
- Metadata from embedded `ComicInfo.xml` or the catalog, manual editing and custom timelines.
- [Cover recognition](docs/COVER-RECOGNITION.md) with covers from the Grand Comics Database (German and English editions). Administrators can choose the issue themselves with **Assign an issue** in the menu of a comic, or put comics outside the catalog, such as fan editions, into an own series.
- Original issues of translated comics and collections, found automatically or entered under **Edit metadata → Originals**, such as `Spawn (1992) #1-2`. Comics without any are labelled, and Hermes suggests likely issues.
- [Organizing](docs/ORGANIZING.md): identified comics are moved into `Library/`, sorted by publisher and series.
- Optional [Metron](https://metron.cloud/) integration for teams, story arcs and summaries. Needs the comic catalog and cover recognition.
- Experimental, resumable omnibus recognition using native image analysis and optional OCR.

### ⚡ Performance & architecture

- On-demand original page delivery without permanent extraction or conversion.
- Persistent RAR indexes, shared archive metadata, bounded caching and decoder fallback.
- Hardened ZIP/RAR access, including ZIP64 compatibility, with reading prioritized over background work.
- Standalone Go server with the frontend embedded; no separate frontend service required.

For technical details, see [Performance](PERFORMANCE.md), [Architecture](ARCHITECTURE.md) and the [v0.6.0 release notes](RELEASE-v0.6.0.md) of the original project.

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

All measurements come from the original project, up to v0.6.0. They have not been repeated for this fork.

### v0.6.0 — standalone release candidates

| Measurement | Observed result |
| --- | ---: |
| RC4 Linux x86-64 executable | 23.87 MiB |
| RC3 resident memory snapshot | 53.2 MiB |
| RC3 observed peak RSS | 84.1 MiB |
| RC3 swap | 0 MiB |
| RC3 sampled page delivery | 2.01–60.89 ms |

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

### Docker (recommended)

Use the ready-made image `ghcr.io/supaeasy/hermes`. [supaeasy/hermes-docker](https://github.com/supaeasy/hermes-docker) has the `docker-compose.yml` and a short guide, also for a NAS. The image includes Poppler and Tesseract, and saves the database before the first start of a new version.

Then download the comic catalog and the reading lists under **Settings → Databases**. To identify comics by their cover, also [enable cover recognition](docs/COVER-RECOGNITION.md#setup).

### Without Docker

This fork publishes no ready-made executables; build the standalone server as shown below. It contains the web interface, so Node.js is needed only for the build.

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

Use a clean generated `webdist` directory and verify no user artwork is present in the frontend build.

[Create the administrator](docs/AUTHENTICATION.md#local-setup-and-recovery), then start the server with your own address and directories. See [Configuration](#configuration) for more variables.

```sh
export HERMES_ADDR=0.0.0.0:8100
export HERMES_PUBLIC_ORIGIN=http://192.168.1.100:8100 HERMES_PRIVATE_HTTP=1
export HERMES_ALLOWED_ROOTS=/media/comics
export HERMES_CACHE_DIR="$PWD/cache" HERMES_RAR_INDEX_DIR="$PWD/rar-index"
./backend/hermes-server "$PWD/data/hermes.db"
```

### Separate development frontend

The following instructions are for development, not public deployment. Configure authentication and the exact development origin before starting either process.

### Requirements

- Go, using the version required by `backend/go.mod`.
- Node.js and npm (development has been tested with Node.js 22).
- Optional: [Poppler](https://poppler.freedesktop.org/) for PDF files, [Tesseract](https://github.com/tesseract-ocr/tesseract) with German data to read the original issues printed in translated comics.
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
| `HERMES_PUBLIC_ORIGIN` | `https://localhost` | Exact address in the browser, without a path. |
| `HERMES_ADMIN_HOME_ONLY` | Unset | Set to `1` if Hermes is reachable from the internet: administrators then have their rights only in the home network. See [Authentication](docs/AUTHENTICATION.md#reachable-from-the-internet). |
| `HERMES_PRIVATE_HTTP` | Unset | Set to `1` to allow plain HTTP with a private IP address. See [Authentication](docs/AUTHENTICATION.md#explicit-private-network-http-mode). |
| `HERMES_ARTWORK_DIR` | `artwork` beside the cover cache | Covers chosen or uploaded by hand. Keep it on persistent storage. |
| `HERMES_METADATA_DB` | `hermes-metadata.db` next to the database | Comic catalog. |
| `HERMES_CATALOG_DIR` | `reading-lists` next to the database | Reading lists. |
| `HERMES_COVER_RECOGNITION` | Unset | Set to `1` to identify comics by their cover. |
| `HERMES_GCD_USERNAME`, `HERMES_GCD_PASSWORD` | Unset | Login for comics.org. Raises the limit from 30 requests per hour to 2000 per day. |
| `HERMES_ORGANIZE` | Unset | Set to `1` to sort identified comics into `Library/`. Needs write access to the comics. |
| `HERMES_METRON_ENABLED`, `HERMES_METRON_API_TOKEN` | Unset | Set to `1` and to your API token to use Metron. Hermes accepts the login under **Settings → Integrations** only over a connection it can tell is protected, so not behind a reverse proxy. |

The frontend development server also accepts `HERMES_BACKEND_URL` (default `http://localhost:8099`).

Two background workers are a sensible starting point. Increase the count gradually on more capable hardware. Higher concurrency is not necessarily faster on a busy mechanical disk.

For Turbo JPEG decoding, `djpeg` must be available on the backend machine's `PATH` with the supported options. Hermes falls back to the native decoder when the optional decoder cannot process an image. Cover dimensions and output quality settings remain the same.

## Security and storage

**Hermes requires authentication and supports administrator/reader accounts.** Follow [local administrator setup and HTTPS configuration](docs/AUTHENTICATION.md) before using it. Keep access restricted; HTTPS reverse-proxy configurations require independent validation. Explicitly configure the backend listen address and protect it behind the intended HTTPS boundary.

Run the backend as an unprivileged user. Give it read access to your media and write access only to the database and cache locations it needs. Only [organizing](docs/ORGANIZING.md) and deleting a duplicate file need write access to the media. Library root validation is an additional safeguard, not a substitute for operating-system permissions or trusted filesystem ownership.

Keep the database on persistent storage. It contains reading progress, registered libraries and generation jobs. Use a consistent SQLite backup before upgrading, and do not run multiple server instances against the same database. Cover files can be regenerated from the source archives if needed. Persistent RAR indexes and retry records are disposable cache metadata; interrupted writes may require rebuilding them. Do not treat them as database backups.

## Development

```text
backend/
  cmd/library/       HTTP library server
  cmd/admin/         Administrator setup and recovery
  internal/api/      HTTP endpoints
  internal/archive/  CBZ, CBR and PDF access
  internal/cache/    Archive cache
  internal/database/ SQLite metadata and job persistence
  internal/scanner/  Library discovery
  internal/thumbnail/ Cover decoding and generation
  internal/coverqueue/ Background generation and scheduling
  internal/metadataqueue/ Background metadata and RAR indexing
  internal/coverid/  Cover recognition and original issues
  internal/downloads/ Comic catalog and reading list downloads
  internal/lore/     Timelines from reading lists
  internal/organize/ Sorting of identified comics
  third_party/rardecode/ Local RAR decoder extension
  third_party/imaging/ Image library with a security fix

frontend/
  src/components/    Reusable interface components
  src/pages/         Library, settings and reader views
  src/hooks/         React hooks
  src/lib/           API client and shared utilities
  src/i18n/          German texts

tools/               Builds and publishes the comic catalog
```

Run backend tests and static checks:

```sh
cd backend
go test ./... -count=1
go vet ./...
```

Run frontend checks (types, tests and build):

```sh
cd frontend
npm ci
npm run check
```

GitHub Actions runs the checks on every push.

Changes should preserve reading progress, archive integrity and responsive page delivery. Performance changes should be measured against comparable workloads before making speed claims. Keep platform-specific filesystem behavior in mind, and document new public functions and non-obvious implementation choices.

## Current limitations

Hermes is a young project. The following are not implemented or not yet offered as supported release features:

- EPUB reading; text selection, search and links in PDF files.
- Complete ComicInfo.xml metadata integration and exhaustive chronology coverage; timelines depend on the available reading lists.
- Cover recognition of collections; Hermes only links them to the issues inside.
- Persistent indexing for all RAR variants (solid, encrypted and multivolume archives may require fallback).
- Automatic deletion of stale persistent indexes.
- Native mobile application.
- Automatic library watching and translation of comic pages.
- Dedicated low-end hardware and Linux OCR validation; fresh-install package testing.
- Experimental omnibus recognition requires review; inferred issue boundaries are not guaranteed.

## Roadmap

The original project names reader improvements, OPDS support, mobile web usability and optional translation as longer-term goals. This fork concentrates on recognizing comics and on reading orders.

The order may change as the project develops. The goal remains the same: a reader that is quick to open, comfortable to use and practical to host on ordinary hardware.

## Project philosophy

Hermes is intended to remain free and open source. Core features should not require a paid tier, external account or mandatory cloud service. Optional acceleration should improve the experience without making specialized hardware a requirement.


## Third-party software

Hermes includes a modified local copy of [rardecode v2.4.5](https://github.com/nwaples/rardecode). See its [original license](backend/third_party/rardecode/LICENSE) and [Hermes modifications](backend/third_party/rardecode/HERMES.md). Binary distributions must include applicable third-party notices.

It also includes [imaging v1.6.2](https://github.com/disintegration/imaging) with a fix for CVE-2023-36308. See its [original license](backend/third_party/imaging/LICENSE) and the [change](backend/third_party/imaging/HERMES-PATCH.md).

---

<div align="center">

**⚡ H E R M E S**

Built for speed. Designed for readers.

Independent. Free. Self-hosted.

</div>
