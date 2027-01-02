# Hermes v0.6.0 — The Multiverse Update

**Authentication · Multiverse · Cinematic timelines · Standalone deployment**

Hermes is a free, self-hosted comic and manga library designed to run on ordinary hardware. This release expands the reading experience while keeping archive access bounded and local.

## What's new

### Multiverse Atlas

![Multiverse Atlas](docs/screenshots/multiverse.webp)

Explore alternate realities through interactive planetary layouts, sourced descriptions and associated characters. Decorative planet positions do not establish canonical relationships. Personal character portraits are not bundled.

### Cinematic timeline

![Branching chronology](docs/screenshots/chronology.webp)

The redesigned cinematic timeline features branching reality layouts, expandable branches, a minimap, story inspection and timeline-specific decorative backgrounds. Explore connected realities and navigate story placements. Personal reading journeys and collected-edition navigation help connect the catalog with your reading. Inferred or unverified locations remain reviewable rather than asserted as exact boundaries.

### Authentication and personal accounts

![Hermes login](docs/screenshots/login.webp)

Administrator and reader roles, per-account progress, preferences, avatars and session management. Local administrator setup and recovery replace public bootstrap. Legacy progress is migrated to the first administrator; personal journeys and preferences are scoped to the signed-in account. The optional remembered-cover mosaic is browser-local and can be disabled and forgotten. It may remain visible after logout if enabled.

### Reader and archive engine

- Decoded image replacement keeps the previous page visible while the next page is prepared.
- Bounded nearby-page caching and prefetching; initial loading remains visible.
- Hardened filesystem authorization, archive limits and cached identity validation.
- Optional ZIP64 end-record compatibility, including a previously rejected 3.39 GB omnibus.

### Security and resource boundaries

- Argon2id password hashing, opaque expiring sessions, exact-origin and session-bound CSRF validation, role checks, login rate limiting and bounded hashing concurrency.
- Account-scoped reading progress, avatars and journeys; authenticated media delivery and administrator-only shared library management.
- Root-confined archive opening with verified file identity, revalidation of cached archive handles, and shared secure filesystem helpers for reader and metadata operations.
- Bounded ZIP central directories and entry counts; bounded RAR dictionaries, solid decompression work and concurrency. Unsupported or unsafe archives may be rejected rather than exhausting resources.
- Encrypted stored Metron credentials with a separate local key; optional integrations remain disabled unless configured.
- Embedded frontend CSP, anti-framing and content-type protection. HTTPS remains recommended; private HTTP is explicit opt-in and does not encrypt traffic.

### Optional metadata and recognition

Metron integration supports protected stored credentials. Experimental omnibus recognition combines native image features, optional OCR, artwork matching and review-only proposals. It is not a guarantee of correct issue identity or exact boundaries. External accounts and OCR are not required for ordinary reading.

The recognition pipeline uses native image features, bounded image decoding, perceptual artwork hashes, catalog evidence and optional persistent RapidOCR workers. Cooperative checkpoints allow supported recognition jobs to pause and resume; reader activity takes priority over background analysis. Optional numbered-divider recovery and evidence fusion help propose issue locations without treating guesses as verified boundaries. Metron references can be resolved and cached for review; provider availability and metadata quality affect results.

### Architecture and consolidation

- Centralized archive signature detection and secure filesystem operations; reuse opened archive handles for page-order and ComicInfo inspection.
- Removed unused backend compatibility wrappers, duplicate implementations and frontend assets; moved experimental and legacy fixtures into test-only code rather than deleting useful coverage.
- Enabled unused frontend declaration checks and retained bounded caches and conservative default worker counts.
- Reduced decorative public assets from approximately 7.38 to 2.07 MiB during consolidation (before the final character-artwork exclusion).
- Standalone Hermes branding replaces Olympus Stack branding; personal character portraits remain private rather than bundled.

### Standalone deployment

The Linux x86-64 RC4 executable embeds the production React frontend. No separate Vite or Node.js server is required at runtime. SQLite remains embedded. See the [main README](README.md) for setup and build instructions and [authentication guide](docs/AUTHENTICATION.md) for administrator setup, exact origins and HTTPS configuration.

## Observed performance

| Measurement | Result |
| --- | ---: |
| RC4 executable | 23.87 MiB |
| RC3 current RSS | 53.2 MiB |
| RC3 peak RSS | 84.1 MiB |
| RC3 swap | 0 MiB |
| RC3 sampled successful page requests | 2.01–60.89 ms |
| Decorative public asset reduction during consolidation | 71.95% |

RC3 memory and timings are short-session observations on the development NAS; browser and separate OCR memory are excluded. RC4 size is measured separately. These are not minimum hardware requirements or cold-storage guarantees.

### Native omnibus scanning (development desktop)

An 899-page Ultimate Spider-Man CBZ was used to compare native scan worker counts. The scan outputs matched across the tested configurations; timings exclude OCR and end-to-end recognition.

| Workers | Native scan time | Speedup vs. sequential |
| ---: | ---: | ---: |
| 1 | 71.487 s | 1.00× |
| 2 | 37.571 s | 1.90× |
| 4 | 22.011 s | 3.25× |
| 8 | 14.013 s | 5.10× |

Parallel CBZ scanning is optional; the default is one worker, and CBR scanning remains sequential in this implementation. Higher concurrency increases memory usage and is not automatically better on mechanical disks or low-end hardware.

### Native feature extraction microbenchmark

| Synthetic 100-page workload | Before | After |
| --- | ---: | ---: |
| Elapsed time | ~233 ms | 98.51 ms |
| Allocated bytes (approximate) | 269 MB | 114 MB |
| Allocation count | ~3.94 million | 4,658 |

Approximately 2.37× faster, with 99.88% fewer allocations by count. Allocated bytes are cumulative benchmark allocations, not resident or peak memory. These results do not measure browser reading or whole-server throughput.

### Experimental recognition validation

| Development fixture / stage | Observed result |
| --- | --- |
| Young Avengers independent initial holdout | 41/42 expected cover anchors detected; 211 candidates; 19.4% raw candidate precision |
| Young Avengers subsequent tuned native scan | 42/42 expected anchors among 204 candidates |
| Young Avengers tuned artwork/OCR evidence fusion | 36/42 correct anchors accepted; no false acceptances among evaluated non-anchors; 75 non-anchor artwork observations missing |
| Ultimate Spider-Man tuned numbered-divider recognition | 37/40 initially; 3 recovered; 40/40 on the development fixture |
| Ultimate Spider-Man tuned OCR/numbered recovery stage | 27.184 s, excluding the separate native scan |

The initial holdout preceded subsequent tuning; the later results are development-fixture results, not independent accuracy estimates. Cover anchors are not verified issue boundaries. Missing observations and ambiguous matches remain reviewable. The OCR stage timing is not an end-to-end speedup measurement against a controlled baseline. See [omnibus analysis](docs/OMNIBUS-ANALYSIS.md) and the [initial holdout report](docs/OMNIBUS-HOLDOUT-YOUNG-AVENGERS-2026-12-14.md) for technical context.

### Low-end-first design

Hermes prioritizes bounded work, modest worker defaults, on-demand page access and reader responsiveness before optional parallel acceleration. A 2–4 GB RAM / two-CPU system is a design target, not a certified minimum. Dedicated constrained-hardware testing remains outstanding.

## Validation

- 183/183 frontend tests passed, with type checking and production build.
- Backend regression and static checks passed for RC3.
- Optional ZIP64 regression cases passed; previously rejected omnibus opened successfully.
- Gitleaks reported no detected secrets in 17 commits during the consolidation audit.
- Dependency scans reported no findings at the time of testing.
- RC3 standalone deployment, embedded JavaScript and CSP verified; RC4 compiled and uploaded.

Fresh-install testing and downloadable binary publication are deferred. RC4 live deployment has not been confirmed in the recorded results. Final publication checks must be completed on the release source. Security scans are not comprehensive security assessments.

## Upgrade notes

Create a consistent SQLite backup before upgrading and preserve the integration encryption key separately if stored credentials are used. Stop other writers before starting a new server instance. First administrator setup migrates legacy reading progress. Do not expose private HTTP mode through public port forwarding; use HTTPS for untrusted networks.

## Known limitations

Dedicated low-end hardware tests, Linux OCR inference validation, fresh-install testing and final race-detector validation remain outstanding. Omnibus recognition is experimental. Solid RAR archives can require sequential decompression. PDF, EPUB, native mobile applications and automatic translation are not supported release features. Browser rendering latency depends on the client, network and image size.

## License and artwork

Hermes software is MIT licensed. Applicable third-party software notices must accompany binary distributions. Decorative timeline and multiverse artwork is retained; personal character portraits and comic archives are not bundled. The screenshots depict a development library and require appropriate artwork permissions before public distribution.

[Main README](README.md) · [Authentication](docs/AUTHENTICATION.md) · [Previous release](RELEASE-v0.5.0.md)
