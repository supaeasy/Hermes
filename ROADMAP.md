# Hermes — master roadmap

Version assignments beyond v0.5.0 are provisional; authentication is the next implementation priority after a bounded read-only review. Refactor incrementally, not a wholesale rewrite.

## Delivered baseline (v0.5.0)
- [x] CBZ/CBR reader, multiple libraries, search, filters, pagination, progress
- [x] Series organization, franchise/universe explorer, reality/continuity views
- [x] Chronology graphs, reading orders, collected edition matching, verified issue locations (partial coverage)
- [x] Offline metadata and synopses, manual editing, custom artwork
- [x] Cover generation, theme support, on-demand pages and prefetch
- [x] Persistent RAR indexes, background indexing/retries, concurrent archive initialization
- [x] Development deployment, test suite, benchmarks and release documentation

## P0 — security and onboarding
- [ ] First-run administrator setup with race-safe single bootstrap
- [ ] Password hashing, sessions, login rate limiting, logout and private API protection
- [ ] User roles, per-user reading progress/preferences/favorites, admin dashboard
- [ ] Password change, session revocation, local recovery procedure
- [ ] Traditional branded first-visit login background
- [ ] Optional animated cover mosaic after logout, explicitly opt-in per device; forget device/background, reduced motion, no unauthenticated cover API
- [ ] Guided setup and replayable tutorial: paths, libraries, themes, first scan, navigation and reading journeys

## P1 — home and personalization
- [ ] Home dashboard redesign; personalized welcome, recent additions, resume reading, recommendations, favorite universes and completion stats
- [ ] Continue Reading rework including issue and universe journeys
- [ ] Favorites for books, series, universes/realities and reading orders; quick toggle and dedicated view
- [ ] Per-user avatars, preferences, customizable home sections

## P1 — unified timeline, multiverse, reading order and omnibus intelligence
- [ ] Rework all three interfaces together; clearer hierarchy, branches, crossovers and navigation
- [ ] Universe-specific guided issue-by-issue journeys: choose universe, order, start/resume, next issue
- [ ] Publication and documented chronology modes, essential/completionist where sourced, owned-only, omnibus-friendly, character/event routes
- [ ] Show order sources, disagreements, missing issues, unknown positions, progress and completion; spoiler-free options
- [ ] Identify issues inside omnibuses, map individual cover/page ranges with evidence and provenance
- [ ] Distinct issue covers in timeline, prefer verified internal cover then permitted provider art then manual selection; fallback clearly labeled
- [ ] Cache issue thumbnails separately; no original archive modifications or duplication
- [ ] Virtual issue identities independent of physical archive; preserve issue completion across overlapping editions
- [ ] Open verified issue start, advance across omnibuses in selected reading order; manual correction for unknown offsets; never guess
- [ ] Improve matching, manual timeline editing and issue boundaries; connect to synopsis and home progress
- [ ] Optional Multiverse Atlas galaxy-style navigation, lazy-loaded
- [ ] Administrator Settings → Integrations → Metron: secure API-token configuration, read-only connection testing/status, cover-recognition and canonical-issue mapping controls, link to Metron account/token management, and Metron attribution/licensing information

## P2 — maintainability and storage
- [ ] Audit duplication, dead code, package boundaries, query efficiency and React rendering; consolidate only where helpful
- [ ] Consistent Go/TS/CSS formatting and theme variables; shared components, manageable files, tests and CI checks
- [ ] Server-side folder picker restricted to allowed roots; validate paths, permissions, space and overlap
- [ ] Configure media, DB, cover cache, artwork, RAR indexes and metadata locations in admin settings where safe
- [ ] HDD-only, hybrid SSD-cache/HDD-media, SSD-only and custom profiles; conservative defaults
- [ ] Safe migration with preview, consistent DB backup, integrity verification and rollback; no arbitrary filesystem browsing
- [ ] Performance Lab: isolated CPU/RAM/network limits, synthetic disk latency, real older hardware validation, exported benchmarks and regression detection

## P2 — library health and archive optimizer
- [x] PDF reading
- [ ] EPUB/OPDS investigation, mobile/PWA/offline reader
- [ ] Archive integrity scan, corrupt page reports, duplicate detection, missing issue/completeness checks
- [ ] CBR/CB7 to CBZ lossless repackaging; stored ZIP vs deflate choices; no default image re-encoding
- [ ] PDF to CBZ optional rasterization with DPI preview and explicit text/vector loss warning; prefer native PDF reading where appropriate
- [ ] Batch conversion dry run, temporary output, page order/count/hash verification, metadata/progress remapping, safe rollback, keep originals by default
- [ ] Optional compression profiles (lossy only explicit opt-in); disk space estimates and reader-priority background jobs
- [ ] Omnibus builder/splitter (separate opt-in tools); never required for virtual issue navigation
- [ ] ComicInfo.xml metadata import/edit/export, smart collections, advanced search, tags, import/export user data, trash/recovery

## P3 — distinctive experiences
- [ ] Hermes Wrapped, reading statistics, optional achievements and reading challenges
- [ ] Collection showcase, random discovery, notes/bookmarks, shareable lists with privacy controls
- [ ] Cinematic panel navigation, optional ambient reading mode, reduced motion
- [ ] Docker, persistent NAS startup, consistent backups and restoration, updates, library watching, cache management, diagnostics

## Back burner — explicitly deferred
- [ ] VR/WebXR, virtual shelves, immersive environments and gesture navigation
- [ ] Kapowarr/Mylar3 external API integrations (not a native acquisition engine); optional import/status sync, authorized sources only
- [ ] Automatic manga translation; community plugin system (exploratory)

## Stable release gate
- [ ] Security review, migrations and backup/restore testing, accessibility, real low-end hardware tests, complete documentation, reproducible install, performance regression checks
