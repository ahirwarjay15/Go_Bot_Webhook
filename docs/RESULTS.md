# Verification record, 25 December 2026

**Experimental build for independent testing.** No hosted deployment, webhook registration, real scheduled delivery, production data access or live Telegram operation was performed. The source revision under test is [0c2ead3](https://github.com/ahirwarjay15/Go_Bot_Webhook/commit/0c2ead34a3570f7d5fc08382a807ac56d6ce7145462ff93523326033921e3221).

## Local results

Go 1.27.5, Linux amd64, GOMAXPROCS=4. Original baseline unit and local integration suites passed. The [baseline](BASELINE.md) covers all 65 supplied files by static scan with focused code review of the execution paths. The [changed files](CHANGES.md) include the code, tests, runtime packaging and replacement documentation. See [README](../README.md) for reproduction commands.

| Check | Outcome |
|---|---|
| gofmt -l . | No paths |
| go mod tidy, go mod tidy -diff, go mod verify | Clean, all modules verified, no dependency drift |
| go vet ./... | Passed |
| go test ./... -count=1 and go test -race ./... | Passed |
| go test -race -tags integration ./... -count=1 -timeout=5m | Passed with a disposable MongoDB 7.0.16 single-member replica set, loopback HTTP fixtures and fake scheduler. Handlers 91.440 s, services 1.530 s, webhook 15.217 s |
| Test enumeration with integration tag | 123 top-level test names including 19 in internal/webhook. The count excludes subtests and does not represent live scenarios |
| Linux amd64 CGO disabled, readonly module, trimpath, stripped build | Passed |
| Local @vercel/go 42.0.1 and @vercel/build-utils 15.17.0 | Produced provided.al2023 x86_64 bootstraps for telegram, task, health, ready, recover and daily. Does not validate a hosted deployment |

The first GitHub run failed during Git checkout because the repository uses SHA-256. The workflow now initializes Git with the correct object format and checks the revision. [The corrected run](https://github.com/ahirwarjay15/Go_Bot_Webhook/actions/runs/51780048724) passed. [Latest code verification](https://github.com/ahirwarjay15/Go_Bot_Webhook/actions/runs/51780395645) also passed, including MongoDB integration, race tests, the Linux production build and all six Go packages.

## What was exercised

- [HTTP checks](../internal/webhook/http_test.go) exercise methods, body limits, malformed JSON, auth, signature rotation and tampering, time windows, stable publication IDs, rounding and quota rejection.
- [Integration checks](../internal/webhook/integration_test.go) send eight simultaneous copies of a prompt, resume input with a new app object, accept a later-arriving lower update ID, reuse a delivered event, change the epoch and reject a second bot. A fresh client reconnects after schema initialization. Most simulated instances share a client and a local process.
- Fake Telegram returns a retry_after of 800,000 seconds. The clock advances six days to an intermediate trigger and then to the full deadline. Tests exercise an early callback, duplicate and stale tickets, cancellation, a lost publication, pin retry, a two-file delivery, links-channel selection, duplicate anime inputs, notice and standalone After Delete, unresolved responses and retained partial copies.
- The eviction tests simulate persisted state at crash boundaries. One drops execution after a recorded acknowledgement and before FSM commit. Another interrupts an idempotent delete and resumes with a separate database client. A network error with no send acknowledgement is left unresolved. No claim is made about every possible instruction boundary.
- Other tests exercise the original deep-link format, UTF-16 offsets, labels, keyboards, owner guards, command aliases and storage layouts. See [parity](PARITY.md). The historical integration-only polling measurement uses a fake HTTP fixture.

## Blink timings

TestIdleAndLatency uses a local Go HTTP recorder, real MongoDB on loopback and fake Bot API HTTP. Each sample makes one private single-file retrieval with configured Blink and Auto Delete off. The process is already running and the schema is installed. Startup measures a fresh client, connection and schema check separately. Each row reports one first request and 20 sequential warm requests. The two runs illustrate host load variability.

| Run | Client setup | First delivery | Warm median | Warm p95 | Mongo commands first / warm mean |
|---|---:|---:|---:|---:|---:|
| Concurrent build and tests | 3.87 ms | 166.32 ms | 106.50 ms | 156.30 ms | 43 / 40 |
| Repeat after packaging | 5.26 ms | 131.69 ms | 42.84 ms | 89.47 ms | 43 / 40 |

Both one-second idle windows recorded zero application Mongo commands, zero Telegram calls and zero publications. This excludes driver topology monitoring and the scheduled daily request. The intentional hold is 10 ms. Acknowledgement writes and FloodWait checks add overhead. No network latency target is guaranteed.

The deadline test injects three seconds of lateness. That is test input. Real QStash jitter and Vercel cold-start latency are unknown. During an approved test, collect late_ms on actual expiry claims, compare to stored UTC deadlines, separate fresh processes from reused instances, and report p50, p95 and maximum alongside failures and sample counts. Also measure Atlas throughput, egress, active CPU, provisioned memory time and connection peaks before increasing traffic.

## Remaining acceptance risks

1. The hosted Git integration, deployment configuration, Go version provisioning, Atlas network policy, signed QStash deliveries, real client UI, channel rights, media fidelity and Post Bot interaction all require dedicated live test resources. No paid infrastructure was enabled. The [cost model](BUDGET.md) has explicit assumptions.
2. Actor ordering applies to known work. Telegram can deliver a lower ID after another update has already run. Across owners, some inherited settings and moderation paths still read and write separately. A per-actor lease does not serialize every writer across the bot. Legacy user bucket membership is a regex lookup. Large datasets and simultaneous membership changes during broadcast expansion need testing.
3. Recoverable handlers can re-enter from the beginning. Effect matching uses the step, method, request parameters and occurrence. Changed inputs, clocks or external content can change these keys. Some inherited best-effort paths handle an error locally instead of surfacing it for retry. The journal and settings receipts do not establish atomicity across every legacy write, external shortener request and Telegram operation. A crash before recording a response can require owner intervention. FloodWait cannot recall concurrent in-flight calls or protect a response lost before persistence.
4. The session encoding requires compatible Go types on both sides of a deploy. Verify upgrades with pending prompts. Batch hydration, large collections, oversized session documents, slow animation sequences, menu registration and multipart exports can exceed a request budget. Export assembly still uses temporary files and 25 MB parts and lacks a durable scan cursor. It excludes webhook journals and redacts settings tokens. Preserve database backups separately.
5. Broadcast pacing is per job. Different owners and ordinary deliveries can overlap. A reserved send may finish after cancellation. Anime progress is chunked, and Force Sub animation runs a bounded cycle. Panel refresh timing differs from the old persistent process.
6. MongoDB and the external queue cannot commit atomically. With no other traffic an orphan can wait for daily or explicit recovery. Delayed cleanup or quota failures can exceed Telegram's deletion window. Dead, ambiguous, unlinked legacy and unsupported task IDs need active operator review. Callback recovery and maintenance have finite per-call limits. Refer to [operations](OPERATIONS.md) before cutover or rollback.

## Additional repeatability check

The following five checks passed ten consecutive runs each under the race detector in 21.003 seconds on the disposable replica set.

```sh
go test -race -tags integration ./internal/webhook -run '^(TestConcurrentUpdatesAndSession|TestInterruptedDeleteAndFreshClient|TestEvictedAfterTelegramAck|TestBatchExpiryDeployment|TestPublicationFailureCancelled)$' -count=10 -timeout=3m
```

## Live acceptance checklist for a separately authorized sandbox

| Action | Evidence to retain without secrets |
|---|---|
| Import the main branch in an isolated Vercel project, run health and authenticated readiness, attempt an unsigned POST | Resolved Go version, 200 responses and rejection status, no Telegram registration |
| Explicitly configure only the test bot, verify getWebhookInfo and one signed daily run | Matching destination and bot, no last error, IST day marker, no duplicate cleanup |
| Compare old-format synthetic links, photo, video and document with custom entity and keyboard | Test account screenshots, ordered message IDs, media type, caption and expected callback values |
| Deliver two files with a two-minute timer and redeploy before expiry | Last copy time, Mongo deadline, callback receipt, confirmed deletion and one replacement with correct deep link |
| Start, cancel and resume each owner flow across fresh processes | No stale prompt mutation, no duplicate post or missing destination, no access for a non-owner |
| Exercise join requests, approval, private and public membership, missing posting rights and channel repair | Observed picker, verification outcome and recovery on each client |
| Test a small pinned broadcast with one blocked sandbox account, then cancel another | Unique per-recipient outcomes, pin states, final report and no new reservations after cancellation |
| Pause the test binding and replay a retired ticket before test rollback | No mutation and no discarded pending updates |

Do not trigger a real FloodWait to run these checks. Keep the synthetic 429 fixture for repeatable timing.
