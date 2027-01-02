# Native omnibus analysis — v0.6.0 integration checkpoint

The research handoff was read in full. Its eleven-collection results are calibration evidence, not independently validated recognition accuracy. Existing work was retained; the preceding backend/frontend regression passed before this integration began. No research scripts were run against the collection and no experimental environment was removed.

## Implemented first increment

- An administrator explicitly schedules one comic archive from Collection → Contained issues → Recognition proposals. Readers cannot schedule or inspect analysis; session authentication and CSRF apply. Manga libraries are rejected at scheduling and execution.
- Jobs live in the local application database. Source size/mtime, detector version and catalog snapshot form a fingerprint. Unchanged completed jobs are reused. Interrupted jobs retain checkpoints; expiring random leases prevent an old worker publishing over its replacement.
- One worker uses the native archive order/cache and existing background coordinator. It checks reader activity between pages and after compressed reads, and yields after approximately two seconds. This is a cooperative boundary, not a hard deadline on image decoding or archive opening.
- Bounded visual features combine adaptive scores, independent contextual peaks, footer layouts and chapter-divider signals. Adjacent candidates are permitted. Landscape images are not assigned fabricated left/right page boundaries. Every result is `review_required`.
- Edition identification reuses the indexed offline catalog resolver, independently of reprint completeness. Typed evidence preserves issue, story, cover-only and unspecified relationships and variant identity. Counts never establish issue inclusion or page boundaries.
- Administrators can inspect an original page on demand and separately verify a mapping through the existing issue editor. Proposals never automatically modify metadata, issue identities, boundaries, progress or source archives.
- The optional CSS 3D showcase is lazy-loaded and uses the existing authenticated cover service. The spine/back are explicitly generated presentation surfaces; thickness is estimated. No original back-cover identity is invented, no WebGL/dependency was added, and no idle animation runs.

The owner's dedicated Collection detail view and expanded remembered login-background implementation remain in place. The stale login-cache test was updated for the current 48-image limit; the background implementation itself was not reverted. The experimental preview server's Host-header authentication bypass was not ported.

## Resource and security limits

| Resource | Current bound |
| --- | --- |
| Active queued/running jobs | 2,000 |
| Physical images per archive | 10,000 |
| Encoded image analyzed | 32 MiB |
| Decoded image analyzed | 16 million pixels; one at a time |
| Candidates per archive | 256; truncation explicitly reported |
| Checkpoint / proposals | 4 MiB / 256 KiB per job |
| Issue thumbnail cache | 64 entries, at most 512 KiB each |
| Analysis status polling | Every five seconds while panel is open and job active |

Completed jobs discard per-page features. Queue scheduling is explicit, not a startup library scan. There is no automatic failure retry loop; an administrator can request a retry. Job records are bounded per book, so persistent storage still grows with the catalog. Source authorization and fingerprint checks happen before and after processing. Uploaded issue artwork accepts validated PNG/JPEG only (2 MiB input, bounded dimensions), re-encodes without source metadata and requires administrator permission.

These controls do not prove low-end hardware responsiveness: decoding one large image, initially opening an archive and building the offline title index can exceed a slice. Full native throughput, peak memory, concurrent-reader latency and NAS timings have not been measured. No 15–30 second throughput claim is made.

## Remaining recognition work

1. A separately approved OCR worker/runtime remains optional. The native pipeline now accepts a non-shell `HERMES_OCR_BIN` worker that reads one bounded JPEG candidate payload from stdin and returns bounded JSON text/boxes. No Python runtime, AI service, GPU or new dependency is mandatory; when unset, analysis completes with `ocr.status=unavailable` and normal reading is unaffected.
2. Edition-specific learned layout clustering, text/indicia evidence and confidence fusion with independently verified boundaries. Current sampling is a lightweight fixed grid, not a numerical reproduction of the Python image pipeline.
3. An independent, manually verified holdout set (including DC and diverse layouts). The proposed 30-book evaluation and production accuracy gate are not complete.
4. Provenance-rich proposal acceptance/history, explicit cancellation and broader operational controls before bulk scheduling is exposed.
5. Verified back/spine artwork and individual-issue showcase support. No archive conversion or splitting.

## Validation at this checkpoint

- Full backend `go test ./...`: passed.
- Backend `go vet ./...`: passed.
- Separate archive decoder `go test ./...`: passed.
- Frontend `npm.cmd run check`: passed; 183 tests in 20 files, TypeScript and production build.
- Targeted synthetic tests cover 100/500/1,000/2,000-job queues, deduplication, source/version replacement, expired-worker fencing, native page order, checkpoint resume, cancellation, invalid images, candidate limits, independent contextual peaks, typed catalog evidence and edition identity without reprint tables.
- API tests cover authentication, roles, CSRF, manga rejection, upload type/size/content validation, extracted private covers and unchanged synthetic archive bytes.
- Build output: the optional showcase is a separate 2.97 kB JS chunk (1.26 kB gzip) plus 3.21 kB CSS (1.12 kB gzip). This is bundle size evidence, not a reader performance benchmark.

Browser appearance, touch/accessibility behavior and reader latency under a real workload still need owner review. Only local temporary databases and synthetic archives were used. Version remains v0.6.0; no Git write, deployment or NAS operation was performed.

## OCR and local measurement update

- OCR runs only after visual candidate selection, never over the whole archive. It crops/resizes one candidate page to a bounded JPEG payload (2 MiB maximum), releases page buffers after each request, and checkpoints `next`, observations and recoverable failures. A worker timeout, malformed response, payload limit or page read error becomes an observation error; it does not fail the archive job. Parent cancellation and reader activity still defer the job. `HERMES_OCR_BIN` is invoked directly without a shell; the worker receives the JPEG on stdin and returns one bounded JSON object on stdout. `HERMES_OCR_ARGS` is split into fixed arguments, never interpreted as shell text.
- OCR output is capped at 512 characters, 64 boxes and 64 KiB of worker JSON. Text adds an `ocr_text` evidence signal and preserves the visual score and `review_required` status. OCR confidence is displayed as evidence only; it never promotes a mapping. Catalog status and typed relationship counts remain separate top-level evidence.
- Focused tests pass for per-candidate resume, recoverable worker failure, unavailable-worker no-page-open behavior, bounded evidence fusion, independent precision/recall/ambiguity reporting and HTTP proposal publication. The synthetic evaluation fixture reports 2 true positives, 1 false positive, 0 missed labels, 66.7% precision, 100% recall and 1 ambiguous label; this is a test of reporting, not production recognition accuracy.
- Local synthetic benchmarks (`go test ./internal/omnibus -run '^$' -bench 'BenchmarkNative(VisualScan100Pages|OCRCandidatePass20Pages)' -benchmem -benchtime=2s`) measured 138.129900 ms per 100-page visual scan, 176,730,391 bytes allocated and 3,935,826 allocations per operation, plus 7.687875 ms per 20-page OCR crop/dispatch pass, 6,696,880 bytes and 1,985 allocations per operation, on an Intel Core Ultra 7 265KF Windows host. These are cumulative allocations, not retained memory or NAS results; the OCR number excludes external worker inference. CPU/RSS and concurrent-reader latency require representative hardware and a configured worker.
- Authenticated HTTP checks against the disposable loopback stack returned expected login, library configuration/scan, Collection preparation (`200`, empty documented contents), original page (`200`, 382,234 bytes), private cover (`200`) and analysis completion (`200`, visual proposal plus `ocr.status=unavailable`). Source archive bytes remained unchanged in the existing API regression test.

## Remaining validation tools (no runtime installed)

### OCR engine decision

The native worker protocol is intentionally engine-neutral. Three lightweight candidates were compared for a Linux AMD64 trial:

| Engine | Accuracy expectation for comic titles/numbers | Resource/deployment profile | License | Decision |
| --- | --- | --- | --- | --- |
| Tesseract 5.x | Strong general OCR, but stylized covers and small issue numbers need calibration | Small distro package and language data; lowest operational complexity and CPU footprint | Apache-2.0 ([official installation](https://github.com/tesseract-ocr/tessdoc/blob/main/Installation.md), [manual](https://tesseract-ocr.github.io/tessdoc/Home.html)) | Safe fallback when footprint is the priority; not installed or measured |
| RapidOCR + ONNX Runtime CPU | Best fit for the existing bounded worker and preserved comic-text calibration | A model plus CPU runtime; moderate memory/startup cost, isolated in the disposable validation venv | Apache-2.0 code/model sources ([project](https://github.com/RapidAI/RapidOCR), [CPU install](https://github.com/RapidAI/RapidOCRDocs/blob/main/docs/install_usage/rapidocr/install.en.md)) | Trial completed; persistent adapter remains optional |
| PaddleOCR CPU | Broadest layout/language coverage, but not necessarily better on this corpus without calibration | Python/Paddle or C++ stack and larger model/runtime footprint ([quick start](https://www.paddleocr.ai/main/en/quick_start.html)) | Apache-2.0 ([project](https://github.com/PaddlePaddle/PaddleOCR/)) | Defer unless RapidOCR/Tesseract holdout results show a gap |

These are engineering expectations from published deployment models, not Hermes accuracy measurements. The approved RapidOCR/ONNX Runtime trial used only the disposable validation venv; Hermes still has no mandatory Python runtime, model, GPU or external service. Tesseract remains the lower-footprint alternative.

### Independent holdout evaluation

> The evaluation manifest and the commands `cmd/omnibus-*` and `cmd/metron-*` in this document were removed after v0.36.1. The tag `v0.36.1` still has them.

`internal/omnibus/evaluation_manifest.go` defines a manifest that references local samples by a non-personal filename and requires an archive SHA-256, page count, split, complete holdout labels and non-overlapping expected/ambiguous pages. `EvaluateManifest` aggregates the existing proposal metrics only after validation. The manifest deliberately contains no archive bytes or production paths. The owner still needs to provide independently labelled representative CBZ/CBR samples (including negative and ambiguous layouts); the handoff's eleven collections remain calibration evidence and are not reused as a holdout.

### Benchmark harness

`go run ./cmd/omnibus-benchmark -ocr-bin <worker> -iterations 100 -concurrency 2 -reader-url http://127.0.0.1:<port>/...` runs the real worker protocol against synthetic JPEGs and, when supplied, probes a disposable local reader endpoint concurrently. It reports OCR throughput and latency plus reader latency p50/p95/p99. On Linux it also reports the benchmark process's CPU percentage and peak `VmHWM` RSS; the short-lived OCR child is not folded into those counters, so worker RSS/CPU should be measured separately with the deployment's cgroup or `/usr/bin/time -v`. Other hosts explicitly report process metrics as unavailable. It never opens or writes a comic archive. Without `-ocr-bin` or `-reader-url`, no inference or reader-latency claim is emitted.

The benchmark output is intentionally not a release claim: representative archives, a configured OCR worker and Linux AMD64 hardware are still required. Background admission is regression-tested so an active reader prevents metadata acquisition; the production worker also rechecks activity between visual and OCR pages and yields at its cooperative slice boundary.

## Persistent V4-C adapter update

The preserved experimental OCR path was adapted rather than recreated. Hermes OCR evidence is now `ocr-v2-v4c` and supports `HERMES_OCR_MODE=persistent` for a configured worker. The lifecycle is lazy, serialized through a one-slot gate, length-frames each bounded JPEG/JSON exchange, enforces the existing timeout and payload/output limits, cancels and restarts a crashed worker, and shuts an idle worker down after 30 seconds (configurable between 1 second and 5 minutes). `HERMES_OCR_MODE=oneshot` or an unset mode preserves the original per-request protocol. `HERMES_OCR_THREADS` and `HERMES_OCR_INTER_THREADS` are inherited by the worker and bounded; the disposable V4-C worker defaults to 6 and 1 and caps OpenCV at one thread.

For providers that opt into the region extension, Hermes sends the two preserved V4-C upper-corner crops (32% wide by 40% high at each side), Lanczos-resized to 1100px. Footer candidates continue to use one lower-region crop. Existing providers receive the first bounded crop unchanged. OCR is still evidence only, and reader activity can cancel an in-flight worker call through the cooperative priority context.

### Disposable worker measurements

On the Windows validation host, using the pinned disposable worker (`rapidocr-onnxruntime==1.4.4`, `onnxruntime==1.32.0`, Python 3.11) and a synthetic JPEG, the existing benchmark harness measured two requests per cover:

| Mode | Covers | Cold p50 | Warm p50 | Overall p50 | Throughput |
| --- | ---: | ---: | ---: | ---: | ---: |
| One-shot compatibility | 2 | 1.536 s | 1.582 s | 1.536 s | 0.64 covers/s |
| Persistent V4-C adapter | 4 | 0.843 s | 0.192 s | 0.192 s | 2.79 covers/s |

These are worker/protocol measurements on synthetic input, not the historical Thor result and not a production claim. The historical V4-C `0.567 s` figure remains a calibration reference from a persistent model on twelve Thor samples; it has not been reproduced on the Hermes host or Linux AMD64.

The Linux-only RSS/CPU counters could not run because this host has no usable Linux/WSL runtime. A local static HTTP endpoint probe was exercised with and without concurrent persistent OCR, but it is not archive decompression and therefore is not a production reader-latency result. No independent labelled samples were available, so precision, recall, ambiguity and false-positive accuracy remain unmeasured; the Thor 12/12 number-occurrence result is explicitly not independent identity accuracy.

The disposable Windows environment occupied approximately 324 MB including Python packages and the benchmark binary; the three RapidOCR V4 ONNX models accounted for 16.2 MB. The portable Node 22.22.0 runtime occupied approximately 99 MB. Package metadata reported RapidOCR Apache-2.0, ONNX Runtime MIT and OpenCV Apache-2.0; these environments are validation-only and are not Hermes runtime dependencies. A Linux AMD64 deployment would need a separately pinned worker bundle and its license notices, while Hermes itself remains Go-only and OCR-optional.

## Native recognition expansion and archive regression

The preserved experiments were adapted incrementally rather than recreated. Native features now retain compact border/layout fingerprints and a dHash-like visual fingerprint for explicitly supplied reference covers; the central illustration is deliberately excluded from layout descriptors. Footer strength/position, red-divider coverage and bottom-white evidence are retained separately. Footer mask OCR and full-page divider OCR are bounded to selected pages and remain optional worker evidence.

Review-only issue proposals combine OCR number/series evidence, OCR confidence, optional reference-cover similarity, layout similarity and divider/footer roles. Proposal weights are serialized as evidence, ties are marked ambiguous, and every proposal remains `review_required`. Ordered proposal anchors produce unresolved start/end boundary proposals only; they never publish collected-issue locations or infer a verified end from an adjacent cover.

The dense-divider mode reproduced the X-Men calibration structure without a global minimum-distance rule. On the local Hickman CBZ it reduced 193 native candidates to 24, retained all 24 labeled divider pages, produced OCR text on 23/24, and left one extra candidate out of the 24-page set. Thor v1/v2 retained 52/51 candidates, missed no calibrated cover pages, and completed persistent OCR with zero worker failures. Calibration identity counts remain separate from independent accuracy: the existing Thor and X-Men labels are experimental proposals, not holdout ground truth.

Corrected native reruns (Windows validation host, persistent RapidOCR V4-C worker, 5-second validation timeout) measured 75.014 s for Thor v1, 57.866 s for Thor v2 and 66.069 s for X-Men. Go heap/RSS and CPU utilization were not captured by the archive harness; no peak-RSS or CPU claim is made. The default OCR timeout remains unchanged. A complete independent Marvel omnibus validation still requires a local, previously unused archive and a separately verified contents/cover manifest; no NAS path was available in this run.

The fixed-grid visual benchmark after fingerprint integration measured 152.259757 ms per 100-page scan, 176,872,377 cumulative bytes and 3,938,914 allocations per operation (`BenchmarkNativeVisualScan100Pages`, 1-second run). This is close to the prior 138.129900 ms / 176,730,391-byte baseline and avoids the earlier allocation-heavy descriptor implementation.

## Final independent holdout: Young Avengers (2022)

The previously unseen `Young Avengers by Heinberg & Cheung Omnibus (2022) (Digital-Empire).cbr` was read through the native CBR decoder and current recognition pipeline without book-specific tuning. It contains 1,018 decoded pages and is 1,536,476,474 bytes. Marvel's published contents list establishes 42 story/issue cover identities when the Director's Cut reprint and Uncanny X-Men material are excluded from the cover denominator ([PRH/Marvel listing](https://prhcomics.com/wp-content/uploads/2021/11/PREVIEWS2021003_DEC_2022_FINAL.pdf#page=76), lines 2189-2204).

The completed persistent RapidOCR run produced 211 review candidates and 211 observations in 270.558 seconds, with zero worker failures/timeouts and 20 empty-text observations. Forty-one of the 42 visually established cover anchors were candidates; Dark Reign: Young Avengers #4 (page 680) was missed. Page 702 was a confirmed interior false candidate. Raw review-candidate cover precision was 41/211 (19.4%) and cover-anchor recall was 41/42 (97.6%). These are candidate-stream metrics, not verified production accuracy. Twenty-two detected anchors had direct OCR-number support; the remaining identities are visual/order assignments or title-only evidence. No identity was automatically promoted and no statistically defensible boundary accuracy is claimed; proposed intervals and the complete issue table are in [the holdout report](OMNIBUS-HOLDOUT-YOUNG-AVENGERS-2026-12-14.md).

Process counters sampled near completion were approximately 195.3 MiB Go working set / 148.796 CPU seconds and 222.1 MiB Python worker working set / 1,604.546 CPU seconds; they are not peak measurements. The unchanged default timeout also behaved as designed: it stopped recoverably at the parent context deadline after 196 observations. Archive bytes and all production state remained untouched.

## Phase 1 detection refinement: bounded layout-cluster support

The missed Young Avengers page 680 had a visual score of 58.08, just below the adaptive threshold of 59. The known interior false candidate at page 702 scored 59.29 and barely passed the previous adaptive rule. Their existing 35-byte border/layout fingerprints were materially different: page 680 matched the repeated cover-border cluster at approximately 0.983 similarity, while page 702 reached approximately 0.921 against the bounded strong-page reference set.

`DetectorVersion` is now `native-visual-proposals-v3`. Selection derives a supporting `layoutSupport` value from at most 96 strongest non-landscape pages. It does not require a cluster for normal detection:

- strong adaptive scores, contextual peaks, footer layouts and chapter dividers remain independent signals;
- a barely-threshold adaptive candidate is retained only with layout support or a stronger score margin;
- a sub-threshold page is rescued only when its score remains within the conservative floor, it is a local prominence peak and it matches a repeated layout cluster;
- `layout_cluster` is evidence only and every candidate remains `review_required`.

When the bounded candidate cap is reached, layout support is only a tie-breaker after signal count and the existing visual/contextual score. OCR remains a post-selection evidence pass, so it can strengthen issue proposals without causing an unbounded archive-wide OCR scan or making a cover dependent on OCR availability.

This keeps unique layouts, borderless covers, variants and publisher/era changes eligible through the independent signals. A unique low-score cover is not discarded merely because it lacks a cluster; the cluster can only add a bounded rescue signal. The implementation is archive-agnostic and performs at most 96 × 35 descriptor comparisons per page.

### Before/after holdout and calibration results

| Fixture | Previous candidates | Phase 1 candidates | Cover anchors retained | Raw candidate precision | Cover recall | Notes |
|---|---:|---:|---:|---:|---:|---|
| Young Avengers holdout | 211 | 204 | 42/42 (previously 41/42) | 19.4% → **20.6%** | 97.6% → **100.0%** | Page 680 rescued; page 702 removed; 162 unmatched review candidates remain |
| Thor v1 calibration | 52 | 52 | unchanged calibration set | unchanged | unchanged | No candidate pages added or removed |
| Thor v2 calibration | 51 | 51 | unchanged calibration set | unchanged | unchanged | No candidate pages added or removed |
| X-Men Hickman divider calibration | 24 | 24 | 24/24 divider anchors | unchanged | unchanged | Existing dense-divider mode unchanged; prior 193→24 reduction retained |

The Young Avengers visual-only native run was measured against the prior visual-only binary with the same CBR decoder and archive. Wall time was 131.731 s before and 132.444 s after. Sampled peak working set was 444,559,360 bytes before and 441,380,864 bytes after; these are process samples, not cgroup peak RSS. New-process cumulative CPU time was 134.734 s; the old process CPU counter was unavailable after exit. The measured change is therefore a small wall-time increase within normal archive/cache variance, with no retained-memory increase. The prior complete OCR run remains a separate 270.558 s reference and is not mixed into this visual-only comparison.

Additional sequential Phase 1 visual scans on preserved local fixtures measured approximately 21.060 s (Thor v1), 21.077 s (Thor v2) and 66.568 s (X-Men) on the current Windows host. These are visual-only runs and are not directly compared with the earlier persistent-OCR timings. Candidate sets were identical to the preserved calibration outputs.

The new synthetic selector benchmark (`BenchmarkNativeSelect1000Pages`) measures the bounded layout comparison overhead separately from archive decoding. It is a local engineering benchmark, not a deployment or NAS claim. Regression tests cover rescue, weak adaptive filtering, review-only status, unchanged divider behavior and candidate bounds.

Focused benchmark output on the current Windows host was 277,189 ns/op, 421,537 B/op and 6,001 allocations/op for `BenchmarkNativeSelect1000Pages`; the same run measured 148.036 ms/op, 176,763,218 B/op and 3,935,985 allocations/op for the existing 100-page visual scan. The earlier 138.130 ms visual-scan value remains the historical comparison point; this run is within local decode/cache variance and the layout selector does not retain page images.

Only one independently labelled unseen omnibus is available in the permitted local workspace: the Young Avengers holdout. Thor and X-Men are preserved calibration fixtures, and the remaining local comics are synthetic security/test archives, so no second real-world unseen precision/recall claim is manufactured. A second publisher/era holdout should be added before treating the 20.6% result as a release gate.

## Phase 2 architecture audit and integration proposal (no major changes yet)

The current architecture already has the required canonical seams; a competing metadata or chronology store is unnecessary:

1. `issue_identities` stores canonical identity references. `collected_editions` and `collected_edition_issues` preserve the sourced contents of an omnibus, including ordered positions and external CBL/provider identifiers.
2. `issue_edition_segments` is the existing virtual-edition seam. It links one canonical issue to a source book and optional start/end/cover pages, carries identity/start/end/cover evidence, source size/mtime, conflict/stale status and explicit shared-page consent. `SaveIssueSegment` is administrator-only and rejects stale, out-of-range or overlapping mappings.
3. `loadIssueEditions` merges deliberate segment corrections, standalone catalog matches and conservative collected-edition matches. It deliberately exposes `verified`, `unresolved`, `conflict` and `stale` rather than inventing a boundary.
4. CBL imports remain ordered external references in `cbl_import_entries`/`reading_timeline_entries`. `cbl_manual_links` protects explicit corrections; automatic reconciliation updates only the existing local comic link and never changes the imported order.
5. Collection/journey preparation derives canonical issue identities from the sourced collected-edition references and reads per-user `user_issue_progress`. Archive page progress remains book-specific. Timeline/chronology and journey code consume canonical identities and imported relationships rather than omnibus proposals.
6. Omnibus jobs currently persist bounded checkpoints and review proposals only. The API exposes original pages and administrator review; publishing a proposal does not mutate identities, segments, CBL data, timelines or progress.

Recommended integration sequence after Phase 1 review:

- Normalize proposal evidence into a durable, bounded review record keyed by `(job, page, candidate, issue_identity)` while retaining the current JSON checkpoint for resumability. Store the detector version, all evidence components, ambiguity and source fingerprint; never store a fabricated verification state.
- Resolve proposals against the existing offline catalog/CBL matcher and `issue_identities`, using series/number/year/publisher, OCR, visual/layout similarity, omnibus position and neighboring accepted references as separate evidence. Variants and reprints remain distinct edition records and use existing `variant_of_id`/number-kind semantics; ambiguous matches remain unassigned.
- On explicit administrator acceptance, write only an `issue_edition_segments` row with manual evidence and validated source fingerprint. Do not create a second issue identity, split an archive or rewrite bytes. Boundary acceptance must remain independently editable for missing covers, variant covers, dividers, spreads and bonus material.
- Expose accepted virtual segments through the existing `loadIssueEditions` path. Keep standalone and virtual reading progress shared through the canonical `issue_identities.id`/`user_issue_progress` key, while preserving book-specific page progress. A future segment identifier may be added to CBL/timeline joins only if needed for navigation; imported order and canonical chronology must remain unchanged.
- Reconcile CBL entries and timeline placements only from already sourced canonical identities or an explicit administrator mapping. Never insert an uncertain proposal into a timeline, generated reading order or chronology branch automatically.
- Add durable review-history, correction provenance and conflict-resolution tests before bulk proposal workflows. Retain bounded queues, reader-priority checks, source revalidation and review-only defaults.

This proposal preserves Collection, CBL reading orders, timeline experiences, per-user completion and original archive quality. Character/facial recognition remains out of scope. The next approval gate is the proposal-record schema and explicit acceptance workflow; no such migration or timeline write was made in this phase.

## Phase 2 exact issue identification (review-only increment)

The second-stage resolver now runs after the unchanged `native-visual-proposals-v3` detector and optional OCR. It reuses sourced `collected_edition_issues` records and, when already present, their matching `issue_identities.id`; it does not create identities or write a collection, timeline, CBL entry, segment, progress record or archive. The API carries sourced contents position into each reference so ordering evidence is retained without introducing a parallel metadata store.

Each issue proposal keeps three independent values: `coverConfidence` (visual candidate score), `identityConfidence` (OCR/catalog/reference-cover/role evidence), and boundary confidence on the separate boundary proposal. Evidence is serialized per signal, including OCR number/series, number kind, canonical publisher/run/year metadata, contents position, variant parent, optional reference-cover/layout similarity, divider/footer role and neighboring contents order. `status=review_required` remains backward-compatible; `state` distinguishes `verified`, `probable`, `ambiguous`, `unmatched` and `rejected` (the last is reserved for an explicit review decision). A `verified` state means bounded evidence is internally consistent; `reviewRequired=true` still prevents it from being treated as an accepted mapping.

The resolver is conservative around collisions. A series explicitly visible in OCR filters same-number references from another series; same-series variants remain ambiguous unless independent cover evidence separates them. `numberKind` remains part of the canonical key, and publisher, series, volume and publication-year fields are retained as canonical evidence rather than guessed from a page. Cover-only catalog relationships are not proposed as issue identities. Candidates without a readable number or without a sourced canonical match remain `unmatched`; they do not create boundaries. Neighboring contents positions can add a small ordered prior only to an already supported, non-ambiguous proposal and cannot create an identity.

Boundary inference remains review-only and unresolved. It ignores unmatched/rejected/ambiguous anchors, keeps cover and boundary confidence separate, and uses the next ordered candidate only as a proposed end-page. Missing covers, variants, promotional artwork, crossovers and duplicate/reprint numbers therefore remain visible for administrator review rather than being silently forced into a canonical issue.

### Phase 2 targeted validation

The focused omnibus package tests pass, including regression cases for two series sharing a number, same-series variant covers, multiple series in one sourced contents list, unreadable/promotional artwork and review-only state/boundary separation. The tests use constructed evidence records to exercise the resolver; they are development fixtures, not independent accuracy labels.

The existing API test fixture remains blocked before analysis begins: `TestOmnibusAnalysisSecurityAndNativeProcessing` receives `400 {"error":"directory unavailable"}` while configuring its `t.TempDir()` library root. The failure is in the existing Windows path-allowlist setup (`librarysecurity.CanonicalDirectory`/`EvalSymlinks`), before Phase 2 code executes; no unrelated infrastructure was changed. Other focused API tests that do not use that fixture continue to run. Real-archive identity accuracy still requires the existing Young Avengers, Thor v1/v2 and X-Men labels to be connected to canonical reference manifests; prior cover-anchor figures remain calibration/holdout evidence, not newly reclassified exact-identity accuracy.

No detector thresholds or archive bytes were changed in this phase. No verified mapping was persisted, and no timeline, Collection, CBL reading order or reading progress was modified. Remaining work is an explicit administrator review/history record and acceptance path that writes only validated `issue_edition_segments`; that migration remains intentionally outside this review-only increment.

## Phase 2 real-world validation (native run vs OCR replay)

The Young Avengers archive is the only permitted real-world archive currently present locally. Its current read-only fingerprint is 1,536,476,474 bytes, 1,018 native pages and SHA-256 `F62244F963A1BF2AD2B44BAEB9D11992A210B0B775602B253B2394B649924DE2`. The preserved RapidOCR JSON records the same path and page count, but it contains no archive size, mtime or hash. Therefore its 211 OCR observations are a page-index-compatible replay, not proof that the historical OCR was run against this exact byte fingerprint; they are not treated as end-to-end validation.

### Fresh native v3, OCR unavailable

The current Go scanner read the CBR through `archive.Open` and `omnibus.Scan` with no OCR provider: 1,018/1,018 pages, 204 review candidates, `native-visual-proposals-v3`, 131.990 seconds wall time, 97,656,832 bytes Go heap in use and 96,774,120 bytes cumulative Go heap allocated at completion. Process RSS and CPU utilization were not sampled. Passing those candidates through the current resolver with the sourced 42-item temporary contents manifest produces 204 `unmatched` proposals and zero identity proposals because OCR/reference-cover evidence is unavailable. Identity precision and recall are consequently undefined (not zero-quality production measurements).

### Preserved RapidOCR replay (not live validation)

The preserved v3 feature export (205 candidates) was joined by page number to the historical 211-observation RapidOCR export and passed through the current resolver with temporary Young Avengers contents labels. This is explicitly a replay: the source archive fingerprint was not recorded in the old JSON, and no worker was live. It produced 119 alternative identity proposals across the 42 expected anchors: 2 unambiguous correct proposals, 22 ambiguous anchors, 18 unmatched anchors and no unambiguous wrong assignment. There were 89 duplicate identity proposals across pages. The raw alternative-proposal ratio 2/119 (1.7%) is not a conventional identity precision metric; page-level coverage was 2/42 (4.8%) unambiguous correct, with the remainder correctly abstained or ambiguous. No proposal was accepted.

The complete issue-by-issue replay table is below. Temporary IDs are evaluation labels only, not Hermes database identities. “Detected page” refers to the unchanged v3 visual candidate; every listed anchor was present in the fresh 204-candidate scan. Evidence and state come from the current resolver replay.

| Expected issue | Detected page | Top proposed identity | Confidence | Evidence | Review state |
|---|---:|---|---:|---|---|
| Young Avengers (2005) #1 | 4 | Young Avengers (2005) #1 | .538 | OCR number, contents | ambiguous |
| Young Avengers (2005) #2 | 27 | — | — | no canonical OCR match | unmatched |
| Young Avengers (2005) #3 | 50 | Young Avengers (2005) #3 | .535 | OCR number, contents | ambiguous |
| Young Avengers (2005) #4 | 72 | — | — | no canonical OCR match | unmatched |
| Young Avengers (2005) #5 | 94 | Young Avengers (2005) #5 | .538 | OCR number, contents | ambiguous |
| Young Avengers (2005) #6 | 116 | Young Avengers (2005) #6 | .533 | OCR number, contents | ambiguous |
| Young Avengers (2005) #7 | 139 | Young Avengers (2005) #7 | .533 | OCR number, contents | ambiguous |
| Young Avengers (2005) #8 | 162 | Young Avengers (2005) #8 | .531 | OCR number, contents | ambiguous |
| Young Avengers Special #1 | 185 | — | — | no canonical OCR match | unmatched |
| Young Avengers (2005) #9 | 222 | Young Avengers (2005) #6 | .534 | OCR number, contents | ambiguous; conflicting number |
| Young Avengers (2005) #10 | 245 | Young Avengers (2005) #10 | .534 | OCR number, contents | probable |
| Young Avengers (2005) #11 | 268 | Young Avengers (2005) #1 | .530 | OCR number, contents | ambiguous; conflicting number |
| Young Avengers (2005) #12 | 289 | Young Avengers (2005) #12 | .535 | OCR number, contents | probable |
| Civil War: Young Avengers & Runaways #1 | 310 | — | — | no canonical OCR match | unmatched |
| Civil War: Young Avengers & Runaways #2 | 334 | — | — | no canonical OCR match | unmatched |
| Civil War: Young Avengers & Runaways #3 | 357 | — | — | no canonical OCR match | unmatched |
| Civil War: Young Avengers & Runaways #4 | 380 | — | — | no canonical OCR match | unmatched |
| Young Avengers Presents #1 | 405 | Young Avengers (2005) #1 | .539 | OCR number, contents | ambiguous |
| Young Avengers Presents #2 | 428 | Young Avengers (2005) #2 | .539 | OCR number, contents | ambiguous |
| Young Avengers Presents #3 | 450 | Young Avengers (2005) #3 | .538 | OCR number, contents | ambiguous |
| Young Avengers Presents #4 | 473 | — | — | no canonical OCR match | unmatched |
| Young Avengers Presents #5 | 496 | Young Avengers (2005) #5 | .538 | OCR number, contents | ambiguous |
| Young Avengers Presents #6 | 520 | Young Avengers (2005) #6 | .538 | OCR number, contents | ambiguous |
| Secret Invasion: Runaways/Young Avengers #1 | 543 | — | — | no canonical OCR match | unmatched |
| Secret Invasion: Runaways/Young Avengers #2 | 566 | Young Avengers (2005) #2 | .536 | OCR number, contents | ambiguous |
| Secret Invasion: Runaways/Young Avengers #3 | 589 | — | — | no canonical OCR match | unmatched |
| Dark Reign: Young Avengers #1 | 613 | — | — | no canonical OCR match | unmatched |
| Dark Reign: Young Avengers #2 | 635 | — | — | no canonical OCR match | unmatched |
| Dark Reign: Young Avengers #3 | 657 | — | — | no canonical OCR match | unmatched |
| Dark Reign: Young Avengers #4 | 680 | — | — | no canonical OCR match | unmatched |
| Dark Reign: Young Avengers #5 | 706 | — | — | no canonical OCR match | unmatched |
| Siege: Young Avengers #1 | 726 | — | — | no canonical OCR match | unmatched |
| Avengers: The Children's Crusade #1 | 758 | — | — | no canonical OCR match | unmatched |
| Avengers: The Children's Crusade #2 | 780 | Young Avengers (2005) #2 | .536 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #3 | 803 | Young Avengers (2005) #3 | .536 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #4 | 825 | Young Avengers (2005) #6 | .534 | OCR number, contents | ambiguous; conflicting number |
| Avengers: The Children's Crusade - Young Avengers | 845 | — | — | no canonical OCR match | unmatched |
| Avengers: The Children's Crusade #5 | 867 | Young Avengers (2005) #5 | .539 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #6 | 889 | Young Avengers (2005) #6 | .535 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #7 | 911 | Young Avengers (2005) #7 | .535 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #8 | 932 | Young Avengers (2005) #8 | .536 | OCR number, contents | ambiguous |
| Avengers: The Children's Crusade #9 | 952 | Young Avengers (2005) #9 | .537 | OCR number, contents | ambiguous |

### Thor and X-Men preserved fixtures

The local workspace contains no Thor or X-Men archive bytes. It contains prior native JSON outputs only, so these are resolver replays, not fresh archive scans or independent accuracy evaluations. Using temporary labels derived from the handoff’s sourced contents:

| Fixture | Expected identities | Preserved candidates | Identity proposals | Unique identities | Ambiguous | Unmatched candidates | Duplicate proposals | Precision/recall |
|---|---|---:|---:|---:|---:|---:|---:|---|
| Thor v1 | Thor #83–120 and Annual #1 (39) | 52 | 39 | 34 | 0 | 13 | 5 | Not measurable without page labels/archive fingerprint |
| Thor v2 | Journey Into Mystery #121–125, Thor #126–152 and Annual #2 (33) | 51 | 36 | 32 | 2 | 16 | 4 | Not measurable without page labels/archive fingerprint |
| X-Men Hickman | 24 divider anchors; chapter 15 unresolved in handoff | 24 v3 divider candidates | 0 (no canonical manifest available) | 0 | 0 | 24 | 0 | Not measurable |

The Thor replays are useful failure signals only: they show how the resolver behaves when OCR observations are joined to an unverified historical export. They do not establish correct or incorrect issue identities. The X-Men result intentionally refuses to invent canonical identities from divider pages or the prior 22-title/23-number calibration counts.

### RapidOCR runtime investigation

At the time of this earlier checkpoint, `HERMES_OCR_BIN`, `HERMES_OCR_MODE` and `HERMES_OCR_THREADS` were unset and the global interpreter had no OCR modules. That historical blocker is superseded by the disposable, project-local Phase 2B environment and live run documented below; global dependencies remain unchanged.

The previously approved disposable trial requires a project-local Python 3.11 environment, `rapidocr-onnxruntime==1.4.4`, the pinned CPU ONNX Runtime package (`onnxruntime==1.32.0` in the preserved trial), Pillow/NumPy and a pinned OpenCV CPU package. The worker must use the existing framed protocol, V4-C’s two upper-corner crops, Lanczos 1100px resize, `intra_op_num_threads=6`, `inter_op_num_threads=1`, OpenCV threads capped at one, bounded payload/output limits and persistent idle shutdown. The model/runtime bundle and license notices must remain outside Hermes’s mandatory Go deployment. Exact OpenCV/model package versions still need to be pinned in a disposable lockfile before installation; no global installation is authorized.

Phase 3 remains gated for the separate reasons recorded in Phase 2B: identity coverage and independent reference-cover/page labels are still insufficient for safe publication.

The API fixture restriction was probed without changing production validation: an isolated directory under the project-local `.validation-node` area passed `os.Stat` but failed the existing `librarysecurity.CanonicalDirectory` call with `directory unavailable` from Windows `filepath.EvalSymlinks`. This confirms the blocker is the test host/filesystem canonicalization boundary, not a reason to weaken the allowlist. The temporary probe source was removed; no production security code changed.

## Phase 2B live OCR and identity validation

The optional RapidOCR runtime was restored without changing Hermes' mandatory runtime. The disposable environment is `.validation-node/rapidocr-v4c/venv`; `tools/rapidocr-v4c/setup.ps1` creates it and installs the exact `tools/rapidocr-v4c/requirements.lock` pins. The persistent worker loads `rapidocr-onnxruntime==1.4.4` once, uses ONNX Runtime CPU `1.32.0`, six intra-op threads, one inter-op thread, OpenCV threads capped at one, bounded 2 MiB input/64 KiB output frames, 512-character text and 64 boxes. The environment is 286.5 MiB across 4,543 files. It is validation-only and not a Hermes dependency; no global Python installation was changed. RapidOCR is Apache-2.0, ONNX Runtime is MIT, OpenCV is Apache-2.0 and the remaining pinned wheels retain their upstream licenses/notices. Linux AMD64 wheels and model licensing still require a deployment-specific check; no production bundle was produced.

The fresh run used the read-only Young Avengers CBR through the native decoder. The archive fingerprint is size `1,536,476,474`, 1,018 pages and SHA-256 `F62244F963A1BF2AD2B44BAEB9D11992A210B0B775602B253B2394B649924DE2`. The unchanged `native-visual-proposals-v3` detector produced 204 candidates. The persistent worker produced 204/204 bounded OCR observations, 0 failures and 0 request timeouts. Stage timings were visual scan 132.637 s, live OCR 191.096 s, resolver 0.601 s, total wall time 324.341 s. Go heap at completion was 6.1 MiB in use / 5.0 MiB allocated; this is not a peak RSS measurement. Process RSS, CPU utilization and reader-latency counters were not sampled by this harness and are not claimed here. The raw hash-bound run is `.validation-node/phase2-live-young-avengers-v2.json`; the clean resolver output with corrected 42-item contents labels is `.validation-node/phase2-live-young-avengers-resolved-v2-current7.json`.

### Identity results against the sourced 42-item contents labels

These are fixture-conditioned review diagnostics, not production accuracy. The contents labels are independently sourced evaluation labels, while the resolver remains review-only and no mapping was persisted. At the 42 known anchors, 24 pages had a top `probable` proposal: 23 matched the expected canonical series/number and one was an incorrect probable (`Secret Invasion: Runaways/Young Avengers #2` read as `Young Avengers #2`). Six anchors were `ambiguous`; each retained an expected sequence-bracket alternative, while three also retained a conflicting OCR-number alternative. Twelve anchors had no identity proposal. Thus accepted-probable precision was 23/24 (95.8%) and accepted-probable recall was 23/42 (54.8%); counting the six review-only expected alternatives gives 29/42 (69.0%) candidate-level coverage, not accepted accuracy. The one wrong probable and all ambiguous alternatives remain review-required.

Across all 204 candidates, 104 non-empty identity proposals occurred on 69 pages and represented 35 canonical IDs; 69 of those were duplicate alternatives. Thirty-nine identity-bearing pages were outside the 42 labelled cover anchors. These extra pages include narrative/interview/timeline material with isolated numbers; they are deliberately not auto-rejected because a complete page-level cover/bonus manifest is unavailable. Page 702 is absent from the v3 candidate stream. Reference-cover visual matching was not exercised because the temporary canonical references contain no reference fingerprints or artwork, so no visual-identity contribution is claimed. The dominant weaknesses are number substitutions (`6` for YA #9, `1` for YA #11, `6` for Children's Crusade #4), unreadable covers in crossover blocks, series-title ambiguity and permissive approximate-title matches on interior text. Sequence bracketing adds transparent alternatives but does not force a match.

| Expected issue | Cover page | Top proposal | Confidence | Evidence | State |
|---|---:|---|---:|---|---|
| Young Avengers (2005) #1 | 4 | Young Avengers #1 | .735 | OCR number + approximate series + contents | probable |
| Young Avengers (2005) #2 | 27 | Young Avengers #2 | .580 | sequence bracket | ambiguous |
| Young Avengers (2005) #3 | 50 | Young Avengers #3 | .734 | OCR number + series + contents | probable |
| Young Avengers (2005) #4 | 72 | Young Avengers #4 | .580 | sequence bracket | ambiguous |
| Young Avengers (2005) #5 | 94 | Young Avengers #5 | .736 | OCR number + series + contents | probable |
| Young Avengers (2005) #6 | 116 | Young Avengers #6 | .789 | OCR + series + neighbor order | probable |
| Young Avengers (2005) #7 | 139 | Young Avengers #7 | .787 | OCR + series + neighbor order | probable |
| Young Avengers (2005) #8 | 162 | Young Avengers #8 | .786 | OCR + series + neighbor order | probable |
| Young Avengers Special #1 | 185 | Young Avengers Special #1 | .712 | title-only catalog match + series | probable |
| Young Avengers (2005) #9 | 222 | Young Avengers #6 (alternate #9) | .704/.580 | OCR conflict + sequence bracket | ambiguous |
| Young Avengers (2005) #10 | 245 | Young Avengers #10 | .729 | OCR number + series + contents | probable |
| Young Avengers (2005) #11 | 268 | Young Avengers #1 (alternate #11) | .722/.580 | OCR conflict + sequence bracket | ambiguous |
| Young Avengers (2005) #12 | 289 | Young Avengers #12 | .722 | OCR number + series + contents | probable |
| Civil War: Young Avengers & Runaways #1 | 310 | - | - | no usable OCR/catalog match | unmatched |
| Civil War: Young Avengers & Runaways #2 | 334 | - | - | no usable OCR/catalog match | unmatched |
| Civil War: Young Avengers & Runaways #3 | 357 | - | - | no usable OCR/catalog match | unmatched |
| Civil War: Young Avengers & Runaways #4 | 380 | - | - | no usable OCR/catalog match | unmatched |
| Young Avengers Presents #1 | 405 | Young Avengers Presents #1 | .737 | OCR number + series + contents | probable |
| Young Avengers Presents #2 | 428 | Young Avengers Presents #2 | .784 | OCR + series + neighbor order | probable |
| Young Avengers Presents #3 | 450 | Young Avengers Presents #3 | .795 | OCR + series + neighbor order | probable |
| Young Avengers Presents #4 | 473 | Young Avengers Presents #4 | .580 | sequence bracket | ambiguous |
| Young Avengers Presents #5 | 496 | Young Avengers Presents #5 | .729 | OCR number + series + contents | probable |
| Young Avengers Presents #6 | 520 | Young Avengers Presents #6 | .783 | OCR + series + neighbor order | probable |
| Secret Invasion: Runaways/Young Avengers #1 | 543 | - | - | no usable OCR/catalog match | unmatched |
| Secret Invasion: Runaways/Young Avengers #2 | 566 | Young Avengers #2 | .713 | wrong series match from OCR number | probable (incorrect) |
| Secret Invasion: Runaways/Young Avengers #3 | 589 | - | - | no usable OCR/catalog match | unmatched |
| Dark Reign: Young Avengers #1 | 613 | - | - | no usable OCR/catalog match | unmatched |
| Dark Reign: Young Avengers #2 | 635 | - | - | no usable OCR/catalog match | unmatched |
| Dark Reign: Young Avengers #3 | 657 | - | - | no usable OCR/catalog match | unmatched |
| Dark Reign: Young Avengers #4 | 680 | Dark Reign: Young Avengers #4 | .727 | OCR number + series + contents | probable |
| Dark Reign: Young Avengers #5 | 706 | - | - | no usable OCR/catalog match | unmatched |
| Siege: Young Avengers #1 | 726 | - | - | no usable OCR/catalog match | unmatched |
| Avengers: The Children's Crusade #1 | 758 | - | - | no usable OCR/catalog match | unmatched |
| Avengers: The Children's Crusade #2 | 780 | Avengers: The Children's Crusade #2 | .729 | OCR number + approximate series + contents | probable |
| Avengers: The Children's Crusade #3 | 803 | Avengers: The Children's Crusade #3 | .795 | OCR + approximate series + neighbor order | probable |
| Avengers: The Children's Crusade #4 | 825 | Children's Crusade #6 (alternate #4) | .733/.580 | OCR conflict + sequence bracket | ambiguous |
| Avengers: The Children's Crusade - Young Avengers | 845 | Avengers: The Children's Crusade - Young Avengers | .654 | title-only catalog match | probable |
| Avengers: The Children's Crusade #5 | 867 | Avengers: The Children's Crusade #5 | .796 | OCR + approximate series + neighbor order | probable |
| Avengers: The Children's Crusade #6 | 889 | Avengers: The Children's Crusade #6 | .787 | OCR + approximate series + neighbor order | probable |
| Avengers: The Children's Crusade #7 | 911 | Avengers: The Children's Crusade #7 | .791 | OCR + approximate series + neighbor order | probable |
| Avengers: The Children's Crusade #8 | 932 | Avengers: The Children's Crusade #8 | .794 | OCR + approximate series + neighbor order | probable |
| Avengers: The Children's Crusade #9 | 952 | Avengers: The Children's Crusade #9 | .795 | OCR + approximate series + neighbor order | probable |

Proposed boundaries remain separate, unresolved review records. The current clean output contains 24 boundary proposals only for non-ambiguous identity anchors; it does not establish actual start/end accuracy, split archives, or alter `issue_edition_segments`. No database, Collection, CBL order, timeline, reading progress or archive bytes changed. Phase 3 is not recommended yet: live OCR and resolver execution now work together, but identity coverage is still limited by OCR number errors, incomplete canonical/reference-cover data and duplicate interior proposals. The next safe step is independent page-level labels/reference artwork and measured sequence-aware review, not automatic publication.

## Phase 2C reference matching and collection-wide reconciliation

The native metadata audit found canonical issue IDs and ordered collected-edition references in `issue_identities`, `collected_edition_issues` and the existing CBL/catalog import tables. Hermes has no provider-owned canonical cover-art blob for those identities. `issue_cover_overrides` is an administrator-uploaded private override and is not treated as public reference artwork. Consequently, real Young Avengers reference-cover matching cannot be measured yet without adding a sourced artwork manifest; no private cover endpoint is used.

The optional reference matcher is now implemented as bounded descriptors rather than a new metadata system. Native features retain the original 64-bit visual fingerprint and now also keep four crop descriptors (full, inset and edge-trimmed crops) plus a 12-byte quadrant color descriptor. `ReferenceCoverFingerprint` accepts the same descriptors for canonical artwork; similarity uses the best crop-resistant visual match with layout and color support. `ReferenceFingerprintCache` is a bounded in-process cache (caller-supplied content key, maximum 2,048 entries) and stores descriptors only, never image bytes. Existing single-fingerprint references remain compatible. Unit fixtures verify stable descriptors, cache eviction and transparent similarity evidence; no heavyweight model or dependency was added.

Collection-wide reconciliation runs after page-level fusion and neighboring contents evidence. It records duplicate identity occurrences and ordered-position conflicts as explicit evidence. A probable proposal with a strong prior-page position conflict and no reference-cover similarity is demoted to `ambiguous` with a bounded confidence penalty; it is never rejected or reassigned. Legitimate repeated issues, variants, reprints and out-of-order material therefore remain reviewable. The resolver does not fill a missing page solely because it occupies an expected position.

### Hash-bound Phase 2C measurement

The same 204-candidate, 204-observation hash-bound Young Avengers artifact was reused; OCR was not rerun. Compared with Phase 2B's OCR/catalog-only pass, the corrected crossover-title tokenization resolves the former Secret Invasion #2 false probable, and collection-order evidence demotes the spurious Young Avengers #1 proposal at page 405. Against the 42 sourced contents labels:

| Metric | Phase 2B OCR/catalog | Phase 2C collection-wide |
|---|---:|---:|
| Correct probable anchors | 23 | 23 |
| Incorrect probable anchors | 1 | **0** |
| Ambiguous anchors | 6 | 8 |
| Unmatched anchors | 12 | 11 |
| Anchors with any expected proposal | 29/42 (69.0%) | 30/42 (71.4%) |
| Accepted-probable precision | 23/24 (95.8%) | **23/23 (100%)** |
| Accepted-probable recall | 23/42 (54.8%) | 23/42 (54.8%) |
| Non-empty identity proposals | 104 | 109 |
| Duplicate alternatives | 69 | 72 |
| Identity-bearing non-anchor pages | 39 | 43 |

The 43 non-anchor pages are all review-only/ambiguous rather than probable assignments. They cluster in narrative/interview/timeline pages containing isolated numbers or mentions of “Young Avengers”; they are not automatically rejected because no complete page-level cover/bonus manifest exists. The remaining 8 ambiguous anchors are pages 27, 72, 222, 268, 405, 473, 543 and 825. The 11 unmatched anchors are the unreadable Civil War crossover block, Secret Invasion #3, Dark Reign #1-3/#5, Siege #1 and Children's Crusade #1. OCR substitutions remain visible on the three conflicting-number pages; sequence alternatives are evidence only.

The development target of at least 90% accepted identity recall is not met (23/42). The result is an honest improvement in precision and one additional expected candidate proposal, not production accuracy. Reference-cover contribution is still unmeasured on real artwork. The Phase 2C artifact is `.validation-node/phase2c-live-young-avengers-current.json`; it is derived from the Phase 2B SHA-256-bound observations and remains review-only. No collection, timeline, progress, issue segment, archive byte or database row was changed. Phase 3 and character recognition remain gated pending sourced reference artwork and independent page-level identity labels.

## Phase 2D canonical reference artwork

### Provider audit

| Existing integration | Metadata | Cover artwork | Access/licensing boundary |
|---|---|---|---|
| Offline Grand Comics Database snapshot (`internal/offline`) | Issue IDs, series, publisher, number, dates, variants, collected-edition rows, reprint/story/cover-only relationships | None in the validated snapshot schema | Local read-only SQLite snapshot; no network credentials or rate limit; source attribution remains the snapshot's responsibility |
| Offline Marvel Database synopsis snapshot (`internal/offline`) | Issue descriptions, publication year/date, stories and source URLs | None | Local read-only snapshot; no network fetch or authentication in Hermes |
| Local CBL/catalog imports | Ordered reading entries, external references and collected-edition contents | None | User-supplied local documents; synchronizer bounds size and revalidates files |
| `issue_cover_overrides` | No canonical metadata; private administrator override only | Private uploaded JPEG | Authenticated local data; explicitly excluded from provider reference matching |

No configured Hermes provider currently exposes licensed individual issue cover bytes or variant cover images. Marvel, Comic Vine and GCD web pages may be used for a separately authorized manifest, but no credentials, scraping client, network fetch or provider terms were bypassed in this phase.

### Reference-artwork seam

`ReferenceArtworkProvider` and `ReferenceArtworkManager` now define the provider boundary without introducing a competing metadata store. A provider owns authentication, attribution, licensing, URL policy and rate-limit compliance. Hermes enforces a 4 MiB image limit, 4096-pixel dimensions, SHA-256 provenance, fingerprint algorithm version, bounded retries (maximum three), bounded concurrency (maximum eight) and optional cache injection. `MemoryReferenceArtworkCache` is capped by item count and bytes; persistent caching is opt-in only when a provider permits it. `AttachReferenceArtwork` copies only descriptors and provenance into existing `IssueReference` records, never image bytes or local archive paths. A deterministic static provider is test-only for independent fixtures.

The retrieval path validates that the returned issue ID and source provenance match the requested canonical reference, decodes dimensions before sampling, deduplicates by canonical ID and keeps variant IDs separate. Cache invalidation is explicit. No provider was configured for the Young Avengers run, so no external artwork was downloaded and no private cover endpoint was reused.

### Young Avengers Phase 2D validation status

The v3 detector, persistent RapidOCR observations and Phase 2C hash-bound artifact were preserved. The visual matcher and cache passed synthetic crop/cache regression tests, but the independent reference-artwork set has 0/42 available entries in the current local environment. Therefore OCR-only and collection-wide numbers remain the measured baseline; visual-only and combined real-artwork precision/recall are **not measured**, and no image from the target omnibus was substituted as a reference.

The development target of zero incorrect probable matches is maintained by Phase 2C (23/23 probable anchors correct after order-conflict demotion), but accepted identity recall remains 23/42 (54.8%), well below the 90% target. The remaining eight ambiguous and eleven unmatched anchors cannot be resolved honestly without independent cover references or additional page labels. Cold-cache/warm-cache provider timings are not claimed because no provider fetch occurred; the in-memory descriptor path is bounded and unit-tested only. Phase 3 and character recognition remain gated until a licensed, independently sourced artwork manifest is supplied or approved.

## Phase 2E external cover hashes and offline references

### Metron investigation (no requests made)

The official Metron API documentation describes `cover_hash` as a perceptual hash generated with Python ImageHash. The documented interoperable value is the default `imagehash.phash()` output: an 8x8/64-bit hash represented by 16 hexadecimal characters. `cover_hash_near` compares Hamming distance rather than equality; the documented default maximum distance is 10, with 20 useful only as a broad candidate search. Metron searches main covers, not variants, and issues without a stored hash are omitted. Wraparound covers require midpoint splitting before hashing. Metron also exposes GCD identifiers, so a provider response can be mapped to Hermes' existing GCD-backed canonical issue IDs without creating a second metadata store. See the [official Metron API documentation](https://github.com/Metron-Project/metron/blob/master/api/README.md).

The existing Hermes `VisualFingerprint` is a native crop descriptor and is not Python ImageHash phash. It must not be sent to `cover_hash_near`, and no compatibility claim is made. The new bounded hash seam validates the 16-character format and computes ImageHash-compatible Hamming distance only; it deliberately does not generate a hash, because exact Pillow resize/DCT behavior has not been reproduced in Go. The reference implementation is documented in the [Python ImageHash phash source](https://github.com/JohannesBuchner/imagehash/blob/master/imagehash/__init__.py).

Metron uses Basic Authentication and publishes rate-limit headers. The current project notice states 20 requests/minute and 5,000 requests/day, with `Retry-After` on 429 responses; clients must honor reset headers, back off on 429/5xx, avoid retrying 400/401/403/404, and use conditional requests where supported. See the [Metron rate-limit notice](https://metron-project.github.io/blog/api-rate-limit-reduction) and [API best practices](https://metron-project.github.io/blog/api-best-practices). No username, password, network request, artwork download or provider activation was performed. Any future adapter requires explicit administrator credentials, terms/licensing review, attribution policy, cache-retention policy and a provider-specific manifest mapping Metron/GCD IDs to Hermes canonical IDs. Credentials must remain outside logs and source-controlled configuration.

The Metron project's own licensing guidance says its database content is CC BY-SA 4.0, but Metron does not hold a license for cover images; cover copyright remains with publishers/creators. Hash-only identification avoids copying those images, while any artwork retrieval/display would require a separate rights decision. See [Using Metron in Commercial Software](https://metron-project.github.io/blog/commercial-api-use). Hermes therefore defaults to hash metadata only and does not cache or serve provider artwork in this phase.

### Offline reference path

Hermes already has the safe local seams needed for independently owned standalone references: `issue_identities`, verified `issue_edition_segments`, catalog-comic matches and the existing `BookArtwork`/cover cache. `issue_cover_overrides` remains private administrator artwork and is excluded. A standalone cover can enter an offline reference index only when its source book is distinct from the target omnibus and its canonical identity is already verified by existing catalog/manual evidence. `LocalCoverReference` carries the existing crop/layout/color descriptors for that standalone CBZ/CBR; `CoverHashReference` carries an optional Metron-format hash. The target book ID and archive SHA-256 are both exclusion keys, so an omnibus cannot validate itself. Unverified proposals, omnibus-derived mappings and malformed/non-Metron hashes are rejected before indexing. The index is bounded (default 2,048 entries), in-memory and rebuildable; no schema migration or persistent provider database was added.

The new `CoverHashReference`, `LocalCoverReference`, `OfflineCoverHashIndex`, `FilterOfflineReferences`, `FilterLocalCoverReferences`, `NormalizeCoverHash` and Hamming-distance helpers are integration seams only. They do not fetch images, promote identities or alter collections, timelines, progress, segments or archives. The existing `ReferenceArtworkProvider` remains the artwork-capable provider boundary; a separate optional `CoverHashReferenceProvider` allows a future hash-only provider without making internet access mandatory.

### Phase 2E measurement and decision

No external reference hashes or independently indexed standalone issue covers are present in the permitted local workspace. Young Avengers independent hash coverage is therefore **0/42**. OCR-only and collection-wide results are unchanged from Phase 2C: 23/23 accepted probable anchors correct, 8 ambiguous, 11 unmatched, accepted precision 100% and accepted recall 23/42 (54.8%). Hash-combined precision, recall, ambiguity and duplicate metrics are **not measured**, because there are no valid reference hashes; no target-archive page was used as a reference. The new unit tests cover strict hash validation, one-bit Hamming distance, target exclusion, verified-only filtering, bounded insertion and deduplication, but are not recognition accuracy evidence.

Recommended next step: obtain owner approval for an administrator-configured Metron hash-only adapter (or a locally verified standalone-issue manifest), then run a cold-cache/warm-cache, hash-bound evaluation against Young Avengers and an unseen publisher/era fixture. Until that approval and independent evidence exist, Hermes remains fully offline and Phase 3 remains gated.

## Phase 2F real reference data preparation

### Metron configuration

The existing `CoverHashReferenceProvider` seam now has a disabled-by-default `MetronHashProvider`. `LoadMetronConfig` reads administrator-only process environment values; it never logs or persists credentials. When enabled, either `HERMES_METRON_API_TOKEN` (preferred Bearer authentication) or the legacy `HERMES_METRON_USERNAME`/`HERMES_METRON_PASSWORD` pair is required. The token takes precedence when both are present. `HERMES_METRON_BASE_URL` defaults to `https://metron.cloud`; HTTPS is mandatory unless a disposable test explicitly sets `AllowInsecureHTTP`. Limits are bounded to 20 requests/minute, 5,000/day and three retries. The adapter sends only read-only `cover_hash_near` issue queries and a one-request connectivity probe; it never downloads cover artwork.

Responses are capped at 4 MiB, authenticated with Basic Auth, and mapped to Hermes only through an administrator-supplied `ResolveGCDIdentity` callback. Unmapped GCD IDs are discarded rather than becoming invented canonical identities. 400/401/403/404 responses are not retried; 429 and 5xx responses use bounded `Retry-After`/exponential backoff, and the local limiter waits cancellably before issuing another request. Provider construction performs no network I/O. `cmd/metron-connectivity` is an explicit, read-only connectivity check.

No Metron request was made in this phase. Credentials were not configured, and no external provider is activated by Hermes startup.

### Local standalone discovery

`cmd/omnibus-reference-discover` is a read-only local tool. It scans a caller-selected directory, reads only the declared cover page from each CBZ/CBR, computes the existing bounded Hermes descriptors, and emits a review manifest. It requires a caller-supplied JSON manifest containing already verified canonical identities; it does not infer or promote identities. It excludes the target book ID and target archive SHA-256, skips unverified entries, never writes archives or databases, and can write only an explicitly requested report file.

Administrator setup (after approving Metron access and terms):

```powershell
$env:HERMES_METRON_ENABLED = "1"
$env:HERMES_METRON_BASE_URL = "https://metron.cloud"
$env:HERMES_METRON_API_TOKEN = Read-Host "Metron API token"
$env:HERMES_METRON_REQUESTS_PER_MINUTE = "20"
$env:HERMES_METRON_DAILY_LIMIT = "5000"
go run ./cmd/metron-connectivity
# Clear the process-local secret when validation is finished.
Remove-Item Env:HERMES_METRON_API_TOKEN -ErrorAction SilentlyContinue
```

For offline references, prepare a JSON manifest containing only existing verified standalone mappings (`sourceBookId`, `canonicalIssueId`, optional `archiveSha256`/`sourcePage`, and `verified:true`), then run:

```powershell
go run ./cmd/omnibus-reference-discover `
  -root "C:\path\to\standalone-issues" `
  -verified-manifest "C:\path\to\verified-standalone.json" `
  -target "C:\path\to\Young Avengers by Heinberg & Cheung Omnibus (2022) (Digital-Empire).cbr" `
  -output ".validation-node\young-avengers-local-references.json"
```

These commands are preparation instructions only and were not executed. A future real-reference validation must bind the report to the target archive SHA-256, compare OCR-only/local-fingerprint/Metron-hash sources separately, and retain all resulting identities as review-only proposals.

### Young Avengers reference coverage report (pre-activation)

| Source | Independently available references | Expected identities with usable evidence | Result |
|---|---:|---:|---|
| Native OCR + catalog/contents | 42 contents labels | 30/42 with any expected proposal; 23/42 accepted probable | Existing Phase 2C baseline |
| Local standalone fingerprints | 0 indexed standalone references | 0/42 | Tool prepared; no local manifest supplied |
| Metron cover hashes | 0 imported hashes | 0/42 | Provider disabled; no credentials/request |
| Combined hash reconciliation | No independent hash set | Not measurable | Review-only validation pending |

This table is a coverage inventory, not an accuracy claim for unmeasured sources.

## Phase 2G Young Avengers Metron validation status

The configured PowerShell session is not available to this process, and the token was not inspected or retrieved. Therefore no Metron request was issued here. Hermes' native descriptors are intentionally not sent to Metron: a valid hash manifest must contain Python ImageHash-compatible `phash()` values for the 42 labelled cover pages, plus a reviewed `gcd_id` → existing Hermes canonical-ID map. The new `cmd/metron-reference-query` command consumes those two local, credential-free manifests and writes only hash results, canonical IDs, timings and errors; it never writes a database or archive and never logs the token.

Run the following from the repository's `backend` directory in the PowerShell session where the token is already configured. The first command remains an explicit connectivity check; the second performs read-only hash queries with the adapter's rate limiter:

```powershell
$env:HERMES_METRON_ENABLED = "1"
go run ./cmd/metron-connectivity
go run ./cmd/metron-reference-query `
  -hashes ".validation-node\young-avengers-phash.json" `
  -gcd-map ".validation-node\young-avengers-gcd-map.json" `
  -max-distance 10 `
  -out ".validation-node\young-avengers-metron-hash-results.json"
```

Expected hash-manifest shape is `[{"page":4,"coverHash":"<16 hex chars>"}, ...]`; the GCD map is a JSON object whose keys are Metron `gcd_id` values and whose values are pre-existing Hermes canonical issue IDs. Do not put the token in either file or command arguments. After the run, clear the process-local token with `Remove-Item Env:HERMES_METRON_API_TOKEN`.

This command establishes Metron hash-only evidence. It does not by itself claim combined identity accuracy: the existing hash-bound OCR artifact and the returned results must be joined by page and archive SHA-256, then reviewed against the 42-item contents labels. Cold-cache and warm-cache timings require one authorized run to create the bounded result artifact; no such measurements exist yet. Current Phase 2G coverage is therefore **not measured** (previously 0/42), and Phase 3 remains gated.

### Phase 2G local manifest preparation

The native CBR decoder extracted only the 42 labelled anchor pages into the disposable `.validation-node` area. The resulting archive fingerprint remains size `1,536,476,474` and SHA-256 `F62244F963A1BF2AD2B44BAEB9D11992A210B0B775602B253B2394B649924DE2`. `backend/.validation-node/young-avengers-phash.json` contains 42 unique pages and 42 valid 16-hex-character hashes. The helper `tools/validation/imagehash_phash.py` reproduces ImageHash 4.3.2's documented default pipeline (grayscale, Pillow LANCZOS 32x32 resize, 32x32 DCT-II, 8x8 low-frequency median threshold); the package itself was unavailable in the isolated environment and was not downloaded because external requests were prohibited. This verifies the Metron wire format and algorithm steps, but is not a claim that a separately installed wheel produced the bytes.

`backend/.validation-node/young-avengers-gcd-map.json` is intentionally `{}`. No local metadata snapshot or database containing verified GCD issue IDs is available in this workspace, and public/API retrieval was not authorized for this preparation step. No validation ID or expected-order label was promoted into a GCD mapping. `cmd/metron-reference-query --validate-only` confirmed 42 hash entries and zero GCD mappings without constructing a provider or making a request.
