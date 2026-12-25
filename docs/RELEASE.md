# Final independent release review · 25 December 2026

**READY FOR ISOLATED TEST DEPLOYMENT**

Proceed only on a separate eligible test project with synthetic content and explicitly approved test accounts. Production migration, live provider behavior and the [24–48 hour soak](SOAK.md) remain **NOT VERIFIED**. There was no live registration, deployment, production access or paid service activation.

[Reviewed code](https://github.com/ahirwarjay15/Go_Bot_Webhook/tree/a0356f3d4a23790f93f9b7c0b28360db58cf704b5874f3b2ef75a8186892f1ab) · [Changes since review 1](https://github.com/ahirwarjay15/Go_Bot_Webhook/compare/ad0bad5aad5a6e2d275c13c142c45ab6ff2b386583566b781f17d945202b258c...a0356f3d4a23790f93f9b7c0b28360db58cf704b5874f3b2ef75a8186892f1ab) · [CI run](https://github.com/ahirwarjay15/Go_Bot_Webhook/actions/runs/51786120092) · [Performance and limits](CAPACITY.md) · [Deployment](../README.md) · [Migration and rollback](OPERATIONS.md)

## Execution trace

1. The six api files use entry and internal/webhook. The local Go dependency graph excludes the admin CLI, bot command package and integration-only workers. Update intake accepts four event types after method, size and Telegram secret checks. The bot comes from validated configuration. A bot, environment database and epoch binding is mandatory. One database is reserved for one bot.
2. MongoDB upserts a bot/update ID. Execution claims an active generation with a nonce and 90-second lease. Inline requests yield expensive work to signed callbacks. A lower known update for the same actor defers its successor. A second versioned lease protects typed chat state. Event completion, session data and a possible anime continuation share one transaction. A subsequent unseen lower ID remains eligible. Completed deduplication spans seven days.
3. Each Telegram mutation checks the outgoing gate, binding, owner, generation and lease in the deployed path. Expiry and broadcast calls also check the source record. Intent precedes the HTTP request. A confirmed result can be reused during replay. A timed-out send can remain unresolved. The synchronous receipt write has a separate three-second limit after caller cancellation. The remote API and MongoDB cannot commit atomically.
4. File delivery preserves storage references, original link syntax, markup and item order. A delivery row snapshots settings, tracks confirmed IDs and the cursor. Expiry counts from completed copying. Each task has a BSON UTC deadline. Deletion runs against up to 100 IDs per operation. Confirmed deletion precedes the notice edit, notice removal or separate follow-up send. The final checkpoint verifies the same deadline and link.
5. MongoDB transactions link tasks and jobs to logical events. Publication is separate. Generation-specific tickets, a stable deduplication ID, six-day staging and the durable publication states allow bounded recovery. A failed publish is eligible after one minute, a missing callback after its wake plus ten minutes and abandoned processing after lease expiry. These are eligibility delays. Recovery requires a subsequent event, the authenticated operator route or daily maintenance.
6. Broadcast chunks check cancellation and reserve recipients. An acknowledged pinned copy stores its ID before pinning. Anime callbacks check the owner and active panel and retain the collection destination and per-file journal. One signed daily request at 22:30 UTC handles 04:00 IST cleanup. See [state transitions and limits](ARCHITECTURE.md).

## Corrections and changed files

All paths below are under internal/. Tests cite the final passing suites. Source-only checks are marked separately.

| Severity | Source and defect | Resolution and evidence |
|---|---|---|
| High | webhook/effects.go attempt.call and webhook/engine.go key, finish. A stalled invocation could outlive its authority. Terminal task writes preceded event ownership validation | Recheck active binding, claim and source before new mutations. Match unexpired ownership on retry and finish. Commit failure state and event together. Keep a per-effect retry minimum. TestReleaseTaskFence rejects expired and replaced owners, TestReleaseMigrationPauseRestore covers retirement |
| High | services/delivery.go Expire and webhook/engine.go execute. A callback at a superseded deadline could classify a still-pending task as finished | Return the new deadline to the scheduler and condition completion on the deadline read. TestReleaseTaskFence advances three hours and replays the old ticket |
| High | handlers/direct_settings.go changeDeletion, settings_callbacks.go HandleSettingsCallback and settings_common.go PatchSetting. Separate writes could leave dependent settings inconsistent. Old panels still had valid keyboards | Read and update dependent toggles and receipts in one transaction. Reject keyboards older than the most recent root. TestReleaseConcurrentSettings, TestReleaseRetiredPanel, TestPanelEquivalence |
| High | services/links.go ShortenURL. Generic discovery forwarded credentials to guessed domains, provider selection used substring matching and cache identity ignored paths | Keep generic discovery on the exact origin, use explicit recognized aliases, require HTTPS with credentials, check decoded echoes and key cache by endpoint. TestReleaseProviderOrigin and services/provider_test.go TestProviderRouting |
| High | database/connection.go Connect. Connection URI preferences could weaken the durability and freshness assumed by the journal | Enforce primary reads and majority read and write concerns. Exercised against a one-node replica set. Actual election and partition behavior remains untested |
| Medium | handlers/broadcast.go HandleBroadcastCallback and webhook/engine.go finish. Draft database errors could appear to be stale clicks or leave a terminal job processing | Propagate cancellation and confirmation write errors. Mark linked interrupted jobs for review. Broadcast chunk, cancellation and resume tests passed. Specific write-failure branches verified by inspection |
| Medium | webhook/http.go Serve and configuredApp. Unrestricted export prefixes could consume scheduling quota. Authentication ambiguity and misconfiguration were possible | Queue exact private owner exports and owner file generation. Check one maintenance header, independent epoch and secrets, token syntax and negative storage ID. Disable Bot API redirects. TestNonOwnerCommands, TestDeploymentConfiguration and HTTP boundary suite |

Additional files in the code commit are webhook/release_test.go, webhook/capacity_test.go, webhook/commands_test.go, webhook/http_test.go and webhook/integration_test.go. The eviction fixture now models a real claimed owner and deadline. The unauthorized export assertion requires zero enqueued work and retains the original no-effects checks. No inherited feature tests were removed. Documentation changes comprise README.md and docs/RELEASE.md, CAPACITY.md, SOAK.md, OPERATIONS.md, BUDGET.md and AUDIT.md. Deployment and module versions are unchanged.

## Feature and fault results

PASS applies to the stated local assertions. [All command names, aliases, permissions, mutations and expected behavior](COMMANDS.md) and the [previous feature inventory](AUDIT.md#feature-parity) remain part of this matrix. The polling baseline is the archived bf90c20 tree in this repository. The menu file matches it byte for byte. All inherited regression tests were rerun. The live polling deployment was outside scope.

| Feature or fault | Status | Evidence and boundary |
|---|---|---|
| Ingress, duplicate and concurrent delivery | PASS | HTTPBoundaries, StrictEnvelope, SignatureRotation, ReleaseFanIn. Same update and same task at 1, 10, 50 and 100 concurrent attempts each performed one operation |
| Ordering, cold restart and interactive recovery | PASS | ReleaseOrderedPrompt pre-inserts three known updates then replays concurrently. ReleaseProcessRestart launches four independent processes with a prompt, input, delivery and duplicate. ExpiredPromptBehindPriorUpdate and ExpiredPromptStaysExpired guard expiry |
| Public, owner, alias, hidden routes, bans and moderators | PASS | 30 routes including contextual commands, 19 aliases, CommandLegacyRoutes, NonOwnerCommands, ModeratorRace and LocalPublicStart. Hidden controls retain owner checks |
| Settings, prompts and older panels | PARTIAL | Eleven direct and prompted paths, dependency race and expired root tested. Full client UI, every shared toggle and cross-owner navigation remain open |
| Files, batch, Blink, buttons, links, repeated retrieval | PASS | CollectionRoutes, BatchExpiryDeployment, DeliverySnapshots, legacy storage and formatting assertions. 100 single and 100 ten-file timings |
| Auto Delete and After Delete | PASS | Deadline extension, provider staging, duplicate and early callback, cancelled task, missing IDs on Telegram, 403, partial delivery, follow-up ambiguity, separate notice and edit checkpoints |
| Publication, lost callbacks, stale processing and quota | PASS | OrphanedPublications injects new, publishing, sent and processing states. PublicationFailureCancelled and QStashPublishWire cover outage and 429. Missing callback models expiry or exhausted retries. Live DLQ behavior unverified |
| FloodWait and transport ambiguity | PASS | FloodDurations tests 1, 10, 60, 600, 3,600, 86,400 and 800,000 seconds and 1 ms early delivery. DisconnectedAtReceipt, InterruptedReceipts, CrashBeforeSendReceipt, SendTimeoutStopsReplay, TemporaryReadFailure and EvictedAfterTelegramAck exercise loss before and after persistence |
| Multiple bots and migration | PASS | Two isolated databases on the same loopback replica set accept the same ID independently. A one-day gate stays local to one bot. MigrationPauseRestore tests pause, epoch replacement, retired tickets, an original-format link and one recovered legacy expiry |
| Broadcast and pin | PARTIAL | Report counts, retry of an interrupted pin without another copy, cancellation during a held copy concurrent with public delivery and a 100-recipient run. Every reservation race and large mixed-client traffic remain unverified |
| Anime and dynamic links | PASS | Concurrent owner collections, picker filter, forwarded source, permission denial, destination snapshots, duplicate and repeated files, owner review and cancellation. External Post Bot behavior remains unverified |
| Force Sub, join requests, repair and animation | PARTIAL | Both modes, delayed join request, keyboard, membership and formatting fixtures. Real rights changes, picker clients and repair pending. Animation is bounded |
| Shortener, stats and private exports | PARTIAL | Fake provider, endpoint constraints, stats dispatch and small exports. Real third-party service and oversized export consistency unverified |
| Telegram media fidelity, client rendering, actual Vercel cold start and QStash jitter | NOT VERIFIED | Require the controlled test project |
| 1,000 or 10,000 daily expiries under a single free queue | FAIL | Includes at least one extra daily delivery. [Computed capacity](CAPACITY.md) |

## Security review

- Review covered the current tracked source, examples, deployment configuration, documentation, GitHub workflow, local audit logs and final GitHub job log. Pattern checks for Telegram tokens, credentialed MongoDB URIs, common cloud keys, private key headers and bearer values found no confirmed secret. The example has blank credentials. This is a heuristic check of these inputs, without a guarantee about arbitrary formats, Git history or provider-side logs.
- The API logger restricts structured attributes. Never publish raw updates, effect responses, configuration, headers, provider requests or database dumps. Active events can contain private user input including settings tokens. Protect database access and backups. Dead and ambiguous records need supervised review. Exports omit wh_ collections and redact the settings token.
- Scheduler verification checks current and next keys, HS256, issuer, exact destination, expiry, not-before and the digest of original bytes. Replay protection comes from the bot, epoch, generation and ownership checks. Maintenance uses a different bearer credential. Preview initialization fails. The CLI alone registers or removes the matching webhook with pending updates retained.
- The shortener transport validates the resolved address at connection time, rejects private and special-use destinations and forbids cross-origin redirects. Use trusted HTTPS providers only. MongoDB queries use typed filters and IDs. The inherited bucket match uses a numeric regex and can be expensive. See [OWASP request validation](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html), [MongoDB acknowledgement semantics](https://www.mongodb.com/docs/manual/reference/write-concern/), [QStash signatures](https://upstash.com/docs/qstash/howto/signature) and [Telegram API](https://core.telegram.org/bots/api).

## Reproduction and validation

Linux amd64, Go 1.27.5, GOMAXPROCS=4. Local fixture MongoDB 7.0.16, single-member replica set on loopback. GitHub CI used MongoDB 7.0.26. The fresh archive build used only tracked files and the existing module and builder caches. Commands below passed on the final code. See [README](../README.md) for the isolated MongoDB and builder setup and [benchmark commands](CAPACITY.md) for the performance pass.

```bash
gofmt -w api cmd entry internal
test -z "$(gofmt -l .)"
go mod tidy
go mod tidy -diff
go mod verify
go vet ./...
go vet -tags integration ./...
go test ./... -count=1
go test -race ./... -count=1
go test -race -tags integration ./... -count=1 -timeout=5m
go test -tags integration -run '^$' -list '^Test' ./... | grep -c '^Test'
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" ./...
GOMODCACHE="$(go env GOMODCACHE)" NODE_PATH="$PWD/../verify/node_modules" node scripts/verify-vercel.cjs
git diff --exit-code -- go.mod go.sum
```

- PASS. No module drift or formatting errors. Enumerated 171 top-level test names including 65 webhook tests. Subtests are excluded. The final integration race suite passed in handlers 91.682 s, services 1.398 s and webhook 69.180 s, with overlapping packages. No race report or deadlock occurred in those runs.
- PASS. Clean archive module checks, vet, unit suite, stripped Linux build and @vercel/go 42.0.1 with @vercel/build-utils 15.17.0 produced six provided.al2023 x86_64 bootstraps. NODE_PATH above is the local tooling location. The README uses a temporary tools directory.
- PASS. GitHub Actions checked out the code SHA and passed all steps, including race integration and Vercel packaging. This report is a subsequent documentation-only commit. The new subprocess fixture initially omitted its synthetic source channel. After correcting the fixture, it observed exactly one copy across a new-process replay. A missing import caught during development was fixed before final validation.

## Open issues and release gates

| Severity | Remaining issue | Required control |
|---|---|---|
| High for migration | No real stable-domain deployment, signed provider delivery, hosted Git import, Atlas network and election exercise or completed 24–48 hour test | Execute [SOAK.md](SOAK.md). No production cutover until results and eligibility are reviewed |
| High for delivery | A process can disappear between external success and persistence. Some legacy handlers re-enter with mutable settings, time or user data. A different effect fingerprint can evade response reuse. A lost 429 before persistence cannot recall an in-flight operation | Keep ambiguous records and journals, reconcile external evidence, test realistic interruptions and avoid blanket replay. Telegram offers no universal exactly-once guarantee |
| High for scheduling | Provider exhaustion or no recovery events during an outage can leave work waiting until daily or explicit recovery. A late task can exceed Telegram deletion eligibility | Cap the pilot, monitor publication failures and lateness, inspect dead letters and recover within the permissible window. Stop if deadlines cannot be met |
| Medium | The experimental database binding prevents two bots sharing a database. All writers must agree on schema, epoch and session encoding. Ordering covers known actors. A later-arriving unseen update cannot be anticipated | One restricted database and project per bot. Drain old writers and exercise deployment compatibility on a synthetic restore |
| Medium | Exports still rebuild local temporary parts without a cursor. Large user buckets, settings snapshots, anime sessions, recipient expansion during membership changes and maintenance under load require limits | Use small fixtures, monitor database size, application memory, transaction deadlines, owner settings conflicts and pause before saturation |
| Medium | An already reserved call can finish after cancellation. Rate pacing is per job. Not every inherited best-effort edit and helper failure has a durable user-visible receipt | Compare Telegram and database histories, including omitted acknowledgements, blocked recipients, owner prompts and simultaneous broadcasts |

No new critical issue was demonstrated by the executed scenarios. Arbitrary interleavings, instruction-by-instruction crash coverage and sustained free-tier capacity have not been proven. The high-severity items block production approval. They are acceptable only in a disposable, monitored experiment with no production or sensitive data. Use the [migration and rollback procedure](OPERATIONS.md) for a future separately authorized decision.
