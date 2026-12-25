# Independent verification 1 · 25 December 2026

Historical record. See [final review](RELEASE.md) and [updated measurements and capacity](CAPACITY.md) for the current release decision.

**Decision — ready for a second isolated review. Production acceptance remains open.** This report supersedes the coverage and risk estimates in [the migration test record](RESULTS.md) and [initial inventory](PARITY.md). No provider registration, live Telegram request, production data access or deployment was part of this review.

| Reference | Scope |
|---|---|
| [Polling snapshot](https://github.com/ahirwarjay15/Go_Bot_Webhook/tree/bf90c20748d23bea0b0d28d978d0e3df05c32315c06e915351b4ac223d10cfaf) | 65 tracked files, 104 top-level tests. The supplied snapshot in this repository is the comparison baseline. Production state and any subsequent polling changes are unknown |
| [Webhook input](https://github.com/ahirwarjay15/Go_Bot_Webhook/tree/b3cbcdd7789492d6bd8a5a376d6e6b808ae616a2546ca477b267575f4346b222) | 91 files, 123 tests. Compared the full tracked trees and checked dispatch, schemas, dependencies, tests, deployment and documentation against the snapshot |
| [Corrected code](https://github.com/ahirwarjay15/Go_Bot_Webhook/tree/776a260da3103d476f6f295aefa1365294b055b6c41d581fe712133a3d93db1e) | 96 files before this report. 157 top-level tests, including 52 in internal/webhook. 34 added tests. All counts include integration-tagged tests and exclude subtests |
| [Audit diff](https://github.com/ahirwarjay15/Go_Bot_Webhook/compare/b3cbcdd7789492d6bd8a5a376d6e6b808ae616a2546ca477b267575f4346b222...776a260da3103d476f6f295aefa1365294b055b6c41d581fe712133a3d93db1e) | 22 code and test files. No change to runtime, module versions, deployment variables or dependency sums. This report, the command matrix, README and operating notes accompany the code |

The review used static file scans, targeted source inspection, route comparisons, clean builds and independent fault injection. The router retains 56 handler references from the polling dispatcher. Menu and canonical command source match the original. See the [input file inventory](BASELINE.md), [command matrix](COMMANDS.md), [architecture](ARCHITECTURE.md), [capacity model](BUDGET.md) and [rollback guide](OPERATIONS.md). Module checksums and selected API usage were reviewed. This does not certify every transitive dependency or external system.

## Findings and corrections

Paths are relative to internal/. Test names in tables omit the Test prefix. PASS identifies a passing local regression scenario. PARTIAL scopes a tested change with additional untested interleavings or branches. No critical issue was demonstrated in these fixtures. The residual risks below are part of the decision.

| Severity | Source and function | Cause and reproduction | Correction | Regression and outcome |
|---|---|---|---|---|
| High | webhook/engine.go App.run, attempt.retry | Expired data was discarded in memory. A delayed /stats or waiting behind a lower update ID extended the persisted prompt. Submit “on” after a 25-hour gap to mutate an expired /set_start | Clear expired data and expiry under a checked lease before checking earlier work. The ordering variant failed again on the intermediate fix and drove the final change | PASS ExpiredPromptStaysExpired, ExpiredPromptBehindPriorUpdate |
| High | handlers/broadcast.go HandleBroadcastCommand, webhook/recovery.go daily | A 429 at the confirmation message made the same event look like a competing draft. Creation-time pruning could remove it during a long suspension | Reuse the originating event, recipient count and key. Age displayed drafts from presentation, retain unpresented active work, handle old rows separately | PASS DraftReplay, DailyBoundaryAndReplay |
| High | handlers/broadcast.go CancelBroadcast and reportBroadcast, webhook/recovery.go bridge and link | Cancel in the gap between confirmation and job creation. Only jobs were considered. Competing retry initializers could reset failed recipients outside ownership | Cancel queued drafts, materialize in the same transaction as the transition, condition completion on processing status and reset failures inside the winning retry transaction | PASS CancelQueuedDraft, BroadcastAcrossChunks, BroadcastResumePinCancel. Simultaneous retry and final-report races remain PARTIAL |
| High | webhook/effects.go attempt.call | Cancel the caller after receiving a Telegram acknowledgement or retry_after. Receipt writes inherited cancellation, and a malformed 429 could miss the shared gate | Finish the synchronous receipt with a separate three-second deadline. Persist the maximum wait, using 60 seconds only for a missing value. Retain uncertainty if MongoDB fails | PASS InterruptedReceipts, FloodDurations, DisconnectedAtReceipt |
| High | handlers/start.go HandleChatJoinRequest, HandleChatMember | Deliver approval first, then an older request with another update ID. A stale pending entry could grant access. Database errors could be ignored | Commit per-chat and member date and update order with pending-list changes. Return write errors to dispatch | PASS ForceModesAndEvents for the private membership transition |
| High | database/users.go AddModerator, BanRegularUser, handlers/admin.go HandleAddMod and HandleBanUser, handlers/settings_input.go HandleSettingsInput | Race six owners for one remaining slot or change roles while banning. Counting and insertion were separate operations | Serialize promotion against the ban document, check roles and quota transactionally, use the same promotion path from the panel. Restore user menu. Require positive moderator IDs | PASS ModeratorRace, CommandLegacyRoutes, LocalPublicStart. Full role interleavings remain PARTIAL |
| High | webhook/router.go buildDispatcher | A command addressed to a different bot could be routed after stripping the suffix. Send /ban@AnotherBot from an owner | Check the intended username before dispatch. Normalize addressed contextual commands | PASS IgnoreOtherBot, CommandLegacyRoutes |
| Medium | webhook/engine.go App.run and attempt.retry | After many successful chunks the first real error could exhaust the failure allowance. Seed an event with 50 attempts | Separate the failure counter from deliveries, staging, contention and FloodWait | PASS RetryBudgetIndependentOfWork |
| Medium | webhook/effects.go attempt.call | Replaying a stored 400 lost the missing-message classification. Transient read errors could become permanent | Retain safe missing-message and unchanged-edit labels. Defer 408 and 5xx reads | PASS InterruptedReceipts, TelegramRefusals, TemporaryReadFailure. Unchanged-edit replay has no dedicated end-to-end assertion |
| Medium | webhook/http.go decodeUpdate and Serve | Submit duplicate envelope fields, multiple secret headers, missing membership data or invalid callbacks | Restrict the envelope to an update ID and one supported event. Require a single Telegram or scheduler authentication header and validate required fields | PASS StrictEnvelope, HTTPBoundaries, DuplicateAuthenticationHeaders, SignatureRotation |
| Medium | handlers/settings_input.go HandleSet* and commandContent, handlers/direct_settings.go handleDirectSettingInput | Direct commands discarded formatted argument entities or used different defaults. Compare bold text and notice offsets to prompted input | Rebase UTF-16 offsets onto the argument and reuse formatting and defaults | PASS SettingTextParity, CommandSettings, PanelEquivalence |
| Medium | handlers/settings_render.go BuildForceJoinPage, RenderAnimation, HandleSettingsCommand and handlers/start.go LoadGateSettings, LoadAnimationConfig, HandleForceJoinCheck | Opening pages wrote normalized configuration. A replay could identify the new panel as its own predecessor | Normalize in memory and skip deletion when panel identity is unchanged | PASS SettingsPageReadOnly. Same-ID replay path PARTIAL by source review |
| Low | services/links.go cacheSet, services/bot_identity.go GetBotIdentity, handlers/anime_channel.go LoadAnimeLinksChannel, database/users.go initializeUserStorage | Expired entries stayed in eviction order. Identity and unused channel or ban caches retained state | Compact the order, cap identity entries at 64, remove redundant destination cache and active ban-cache writes | PASS CacheEvictsExpiredOrder, GetBotIdentityReusesCachedIdentity, LinksPicker. Long-running heap profile NOT VERIFIED |

An intermediate moderation fix broke the inherited LocalPublicStart test by preventing restoration of a historical banned moderator. The generic storage primitive retains its original behavior. Only the command uses the transactional role guard. The original regression assertion is unchanged.

## Feature parity

| Polling feature | Webhook result | Scope of evidence |
|---|---|---|
| Update routing, four allowed types, secret, method and size checks | PASS | Message, callback, join request and member fixtures, malformed requests and duplicate headers |
| Worker startup, polling lease, cleanup loops and change streams | PASS | Inspected the API dependency graph and application entrypoints. No deployed worker startup. Idle sample below |
| Durable acceptance and deduplication | PASS | Eight concurrent requests for one prompt, replay, lower unseen ID, separate app objects, rejected database binding and disconnected client |
| Ordering across simultaneous instances | PARTIAL | Known actor predecessors and membership date ordering tested. An already executed update cannot anticipate a future arrival |
| Typed FSM, prompt expiry, cancellation and active generation | PASS | Cold object restoration, delayed expiry, old callbacks and explicit cancellation. Compatible Go session types required across releases |
| Menu, hidden commands, aliases and permission checks | PASS | [30 routes and 19 aliases](COMMANDS.md). Restricted routes rejected for a non-owner. Public /cancel fallback preserved |
| Settings and UI | PARTIAL | All eleven direct and prompted settings paths, eight page opens, dependent toggles, frame completion and formatting assertions. Full client navigation outstanding |
| File and batch generation, permanent links and existing storage IDs | PASS | CollectionRoutes, LocalLegacyProtection, DeeplinkTokenFormat, BatchExpiryDeployment and DeliverySnapshots |
| Delivery order, Blink, buttons and retrieval after expiry | PASS | Copy IDs 5 then 6, italic Blink, at least 10 ms before delete, next Bot API call is copy. Re-retrieval with Blink disabled. Receipt and gate checks still cost database round trips |
| Physical media quality, original forwarding properties, custom emoji and client appearance | NOT VERIFIED | Uses server-side references. Fixtures verify parameters and helper formatting without actual client media |
| Auto Delete and After Delete | PASS | Due-time and snapshot fixtures, retained partial IDs, early and duplicated tickets, permanent refusal, missing message, standalone and edited follow-ups, restore link and remove callback |
| FloodWait, retry gates and scheduler staging | PASS | Fake clock and signed callbacks for 1, 10, 60, 600, 3,600, 86,400 and 800,000 seconds. Early by 1 ms, replay and six-day staging checked |
| Anime generation and destination selection | PASS | First launch, CanManageChat, forward, denied posting rights, destination snapshots, per-collection deduplication, repeat in a new collection, cancellation, ambiguous-send review and confirmation tested |
| External Post Bot conversation | NOT VERIFIED | AnimeAutomationButtonAndRetry checks the automation contract locally |
| Force Sub | PARTIAL | Normal and join-request gating, verification, approval, delayed events, inherited labels, mode, animation and media helpers. Real groups, picker, repair and rights transitions need client tests |
| Broadcast, pin and reports | PARTIAL | 22 recipients across chunks, 20 successes and two 403 blocks. Replay, pin retry, draft resume and cancellation exercised. Overlapping large jobs and every report race remain open |
| Shortener, stats and exports | PARTIAL | Mocked provider in integration-only services/provider_fixture.go. Stats dispatch and three small document sends checked. Large export consistency unverified |
| Ban and moderator storage | PASS | Command writes, owner checks, capacity race and legacy restoration |
| Daily cleanup, expiry recovery and stale generations | PASS | Signed replays across the 22:30 UTC boundary, maintenance idempotence, cancellation and orphan recovery |
| MongoDB and multiple bots | PARTIAL | Rejected second binding, fresh client, versioned leases and real transactions. One database and project per bot. No Atlas failover or multi-project load test |
| Linux and Vercel packaging | PASS | Six local bootstraps built from the production packages |
| Hosted Vercel, QStash and Atlas behavior | NOT VERIFIED | Platform registration, provider jitter, hosted import, actual network policy, cost and sustained capacity require isolated live testing |

## Crash and retry evidence

| Injected boundary | Evidence and observed behavior |
|---|---|
| Before durable intake or during claim | DBUnavailable, DisconnectedAtReceipt and ClaimOrderingAndTimeout. A failed database check returns 503 with no accepted event. A cancelled context leaves accepted work available |
| Send intent written, response lost | CrashBeforeSendReceipt and SendTimeoutStopsReplay. A simulated panic or timeout blocks a second send. DisconnectedAtReceipt closes a real client after a fake copy response, leaving a sending record that causes an ambiguous result from another client |
| Telegram acknowledgement saved, session commit interrupted | EvictedAfterTelegramAck. Advance beyond the processing lease, recover and replay the cached response with no repeat send |
| Task created, publication failed | PublicationFailureCancelled and QStashPublishWire. A queue error or quota response cannot become a confirmed publication. Cancellation is checked before work |
| Publish checkpoint lost or provider stops callbacks | OrphanedPublications. Seed new, publishing and sent states, advance eleven minutes, invoke recovery and submit the old ticket. One delete operation completes. This models the effect of retry exhaustion, without a live provider DLQ |
| Claimed work interrupted before deletion | OrphanedPublications simulates abandoned processing ownership. InterruptedDeleteAndFreshClient interrupts an exact-ID delete and resumes through another connection |
| Deletion succeeded, result lost | RetryExpiryWhenAckLost and TelegramRefusals. Repeat only an idempotent deletion against the same IDs. Already absent is safe. Permanent denial stops the follow-up |
| Follow-up pending or response unknown | AfterDeleteDeferredAndAmbiguous and DeliverySnapshots. A confirmed rejection can resume while the underlying deletion runs once. An unknown send result retains an unresolved event |
| Time crossed the original due date during deployment | BatchExpiryDeployment retains both IDs, rejects early work, then receives a replacement callback three seconds late and duplicate tickets. The three seconds are simulated input |
| Temporary Telegram read rejection | TemporaryReadFailure distinguishes 408, 500 and 503 reads from confirmed 400 and 403 errors and uncertain mutations |

A process kill at every possible instruction was not executed. Tests use fresh app values, selected separate clients, a disposable replica set, synthetic responses, injected persisted states, cancelled contexts and a controllable application clock. They cannot establish exactly-once Telegram delivery. Review unresolved sends with independent evidence before taking action.

## Process and data audit

- The active graph is api → entry → internal/webhook. The original test-only workers and polling measurement are excluded by build tags. The shared transport still recognizes polling method names. The webhook interceptor rejects getUpdates, setWebhook and deleteWebhook. Explicit rollback runs in cmd/admin. No deployment entrypoint imports that command.
- Runtime initialization uses sync.Once, a connection mutex, a shared HTTP client and a MongoDB pool of at most six connections per server per client. Request-local dispatch, typed FSM maps, effect occurrence counters and local lock stripes are disposable. MongoDB owns bot binding, update keys, session versions, actor leases, outgoing waits, operations, task generations, recipient and link records. Local locks cannot coordinate multiple deployments.
- A project and database belong to one bot. Legacy collections rely on this boundary. A 90-second claim exceeds the configured 60-second function duration. Active and ambiguous work must remain available. Completed event deduplication is finite at seven days. A sufficiently late external replay after retention can execute again.
- Blink, bounded animation and chunk pacing run during requests. There is no recurring application timer, membership scan, polling keep-alive or persistent change stream. A driver can still monitor topology, sockets and DNS while warm. A single scheduled daily maintenance request is expected.
- The [schema guide](OPERATIONS.md) covers indexes and additive fields. Important lookups use composite keys, status and deadline indexes or actor and order indexes. No destructive conversion was introduced. Query plans at representative Atlas sizes, the legacy user-bucket regular expression, draft retention predicates and retry updates over many failed recipients require separate measurement.

## Provider verification and limits

Checked against the official documentation on 25 December 2026. See [capacity calculations](BUDGET.md) for CPU, memory, bandwidth, connections, broadcasts, retries and multiple bots.

- [Vercel Go](https://vercel.com/docs/functions/runtimes/go) uses the root module and exported HTTP functions in api. The project configures 60 seconds. [Function limits](https://vercel.com/docs/functions/limitations) and [Hobby eligibility](https://vercel.com/docs/plans/hobby) require independent checks for the target account, including noncommercial use. No native [Vercel Queues](https://vercel.com/docs/queues) managed Go push adapter was established for this project.
- [QStash requests](https://upstash.com/docs/qstash/api-reference/messages/publish-a-message) use whole-second Unix not-before timestamps rounded up, three requested retries, a 55-second timeout and a stable ticket hash. [Verification](https://upstash.com/docs/qstash/howto/signature) checks a rotating HS256 signature, issuer, destination, validity and body hash. The [UTC schedule](https://upstash.com/docs/qstash/features/schedules) is `30 22 * * *` for 04:00 IST the next day.
- [QStash Free](https://upstash.com/pricing/qstash) lists 1,000 daily messages including retries, seven-day maximum delay, three days of logs and dead letters, parallelism ten and named queue parallelism two. The application uses direct pushes, stages at six days and makes no assumption of indefinite provider retention. The application-selected retry count does not establish a provider-wide maximum. One daily invocation leaves at most 999 single-stage expiries with zero retries and no other queued work. 1,000 and 10,000 daily expiries **FAIL** this budget.
- [Atlas Free](https://www.mongodb.com/docs/atlas/reference/free-shared-limitations/) throughput, storage and network limits can bind sooner. [Driver pools](https://www.mongodb.com/docs/drivers/go/current/connect/connection-options/connection-pools/) are per process and server. Telegram [retry_after and deletion restrictions](https://core.telegram.org/bots/api) still apply after any provider outage.

## Execution record

Linux amd64, Go 1.27.5, GOMAXPROCS=4. MongoDB 7.0.16 was bound to loopback on port 27099 with a disposable single-member replica set named local. All application calls used synthetic IDs and local or simulated services. The [CI workflow](../.github/workflows/ci.yml) sets up its own MongoDB 7.0.26 container. The following checks passed on the corrected code.

```sh
gofmt -w api cmd entry internal
test -z "$(gofmt -l .)"
go mod tidy
go mod tidy -diff
go mod verify
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
go test -race -tags integration ./... -count=1 -timeout=5m
go test -tags integration -run '^$' -list '^Test' ./... | grep -c '^Test'
go test -tags integration ./internal/webhook -run '^TestIdleAndLatency$' -count=1 -v
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" ./...
GOMODCACHE="$(go env GOMODCACHE)" NODE_PATH="$PWD/../verify/node_modules" node scripts/verify-vercel.cjs
git diff --exit-code -- go.mod go.sum
```

The local NODE_PATH points to the isolated installation of @vercel/go 42.0.1 and @vercel/build-utils 15.17.0. Use the workflow's temporary install path on CI. All six endpoints packaged as provided.al2023 x86_64 bootstraps. Formatting and module diffs were empty. The final local integration race run passed with handlers 90.645 s, services 1.202 s and webhook 45.634 s. Package timings overlap.

[GitHub Actions run 51784211963](https://github.com/ahirwarjay15/Go_Bot_Webhook/actions/runs/51784211963) passed on the corrected code commit, including checkout verification, module checks, unit and race runs, replica-set integration, production build and six endpoint packages. The following documentation-only commit carries this report.

### Local performance and idle sample

TestIdleAndLatency measured single-file retrieval with Blink and without expiry, local fake Bot API and a real loopback replica set. Each first request used a fresh client on an initialized database. Each warm distribution contains 20 sequential requests. The Go process was already running.

| Sample | Pool and schema | First request | Warm p50 | Warm p95 | Driver commands first / warm mean |
|---|---:|---:|---:|---:|---:|
| During audit | 6.10 ms | 72.99 ms | 74.74 ms | 130.84 ms | 43 / 40 |
| Final code | 14.09 ms | 70.37 ms | 52.54 ms | 88.80 ms | 43 / 40 |

Both one-second idle windows recorded zero application MongoDB commands, zero Telegram requests and zero queue publications. These are short observations. Vercel process startup time, actual scheduler lag and live end-to-end latency remain unmeasured.

## Outstanding risks for review 2

| Severity | Area and cause | Next independent check |
|---|---|---|
| High | An unrecorded Telegram response can leave uncertain delivery. Effect keys include inputs and occurrence, which can change on replay. Some inherited handlers consume errors locally | Restart between each remaining write and external call. Inspect effects and per-item journals before any manual resend. Test real UI review paths using approved fixtures |
| High | A queue outage without incoming traffic can leave intents until daily or manual recovery. Telegram deletion deadlines can pass. A lost 429 before persistence cannot stop already in-flight calls | Measure delayed requests, lag, dead letters, monitoring and bounded recovery on a dedicated project. Keep the usage cap enabled |
| High | No hosted acceptance. Git SHA-256 import, selected Go deployment, provider signatures, clock alignment, account eligibility, Atlas reachability and quotas could block operation | Run the [isolated live checklist](RESULTS.md#live-acceptance-checklist-for-a-separately-authorized-sandbox) with a dedicated test bot and test channels |
| Medium | Sessions depend on compatible Go types. Some shared settings are separate reads and writes across owners. Identity caches can lag a username change | Rehearse mixed-version deployments, renames, cross-owner edits, overlapping chat actions, membership and multiple simultaneous bot projects |
| Medium | Large exports use temporary files and 25 MB parts without a resumable cursor. Large batch inputs, animations, user buckets, draft scans and retry transactions can exceed function or document limits | Scale synthetic datasets and check query plans, request memory, deadlines, cleanup backlog and storage headroom before raising volume |
| Medium | Broadcast pacing is per job. Ordinary traffic and different owners can overlap. A reserved send can complete after cancellation. Animation runs a bounded cycle | Load test multi-owner traffic, cancellation while reserved, recipient changes and report totals. Compare client rendering, repair flows and Post Bot behavior |

Retain the current pause and rollback procedure. No automated production transition is authorized by these results.
