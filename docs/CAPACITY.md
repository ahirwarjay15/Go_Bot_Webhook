# Final performance and free-tier review

25 December 2026 · [corrected source](https://github.com/ahirwarjay15/Go_Bot_Webhook/tree/a0356f3d4a23790f93f9b7c0b28360db58cf704b5874f3b2ef75a8186892f1ab)

This revision supersedes the earlier [illustration](BUDGET.md). These are isolated Linux measurements and explicit planning assumptions. No hosted performance is certified.

## Reproduction and scope

Use the loopback replica set from the README. The [capacity test](../internal/webhook/capacity_test.go) uses GOMAXPROCS=4 and a six-connection monitored pool, majority concern, a local fake Telegram HTTP server and a queue simulator. The Go test process includes the HTTP fixture. Run without the race detector for timing.

```bash
RUN_LOCAL_TIMINGS=1 GOMAXPROCS=4 go test -tags integration ./internal/webhook \
  -run '^TestRelease(Capacity|AnimeOwners|ProcessRestart)$' -v -count=1 -timeout=4m
```

Elapsed time covers HTTP handler entry to response in a recorder, including the inline Bot API work. Acknowledgement and delivery overlap in these samples. The end of an inline call includes the database commit and maintenance checks. Setup, DNS, TLS, public network and cold VM provisioning are excluded. Quantiles use nearest rank. CPU is user plus system from getrusage, excluding mongod. Peak RSS is cumulative within the test process. Wire counters wrap the MongoDB and Telegram TCP dialers and include protocol bytes. They exclude queue and inbound HTTP transport, kernel overhead and hosted observability. Commands are driver events, which differ from provider-billed operations.

## Measured results

| Path | Samples | p50 ms | p95 ms | p99 ms | Wall s | Process CPU s | Mongo commands | Telegram calls | Publications |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Warm single, Blink | 100 | 69.03 | 94.14 | 227.19 | 7.022 | 2.029 | 4,800 | 400 | 0 |
| Warm ten-file batch, Blink | 100 | 163.85 | 268.99 | 359.26 | 16.346 | 5.379 | 11,100 | 1,300 | 0 |
| Single, Blink and two-minute expiry | 20 | 108.26 | 132.81 | — | 2.237 | 0.517 | 1,260 | 100 | 20 |
| Expiry with follow-up edit | 20 | 20.25 | 33.98 | — | 0.460 | 0.196 | 440 | 40 | 0 |
| Broadcast to 100, no pin | 6 callbacks | 2,016.97 | — | — | 10.150 | 0.703 | 1,364 | 101 | 5 continuations |

The broadcast required one additional initial publication before timing. Five 20-recipient chunks and one report delivered 9.85 recipients per active second. The simulated clock advances directly to each dispatch. Actual throughput includes scheduler gaps. The timer fixture submitted 20 callbacks at the simulated stored deadline. Early by 1 ms and three seconds late are separate injected cases. Provider publication rounds up to whole seconds adding less than one second of quantization. Actual push delay remains unknown.

Blink send to delete measured 16.43 / 23.78 / 97.11 ms at p50 / p95 / p99. Delete to first copy measured 5.66 / 11.63 / 13.32 ms. These intervals include the 10 ms intentional hold on the first leg, local HTTP and durable checks. No end-to-end latency target follows.

| Simultaneous distinct users | Wall ms | p50 ms | p95 ms | p99 ms | CPU ms | Peak checked-out | Mongo commands | Copies / webhooks |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 70.37 | — | — | — | 17.82 | 1 | 50 | 1 / 1 |
| 10 | 200.32 | 181.66 | — | — | 167.07 | 6 | 500 | 10 / 10 |
| 50 | 856.46 | 718.68 | 835.02 | — | 793.51 | 6 | 2,500 | 50 / 50 |
| 100 | 1,785.57 | 1,381.92 | 1,761.76 | 1,767.58 | 2,031.62 | 6 | 5,000 | 100 / 100 |

All distinct-user requests completed inline. Measured peak RSS through the above workloads was 41,340 KiB. Separate fan-in tests repeated the same webhook and the same expiry at all four levels with one copy and one deletion per level. These bursts exceed the database rate expected on Atlas Free. They only test contention on loopback.

### Process restarts, idle traffic and generation

- Four independent OS process launches against the same synthetic database took 71.62 ms to prompt, 85.55 ms to consume input, 124.97 ms to serve a file and 14.57 ms to deduplicate the same update. Each includes executable startup, new pool, request and exit. One sample per stage cannot characterize Vercel cold starts.
- During 61.001 s idle the application initiated zero Telegram requests, zero MongoDB commands and zero queue publications. MongoDB driver background traffic still measured 1,050 B sent and 10,542 B received. Process CPU was 33.35 ms. Do not extrapolate a reduction in total bytes from this short observation.
- Two concurrent one-episode anime callbacks for different owners completed in 93.55 ms including both storage copies and both destination posts. That is 21.38 items/s for this local two-item burst only. A longer collection intentionally spaces posts by 3.1 seconds and schedules another chunk after up to three items. Real per-channel throughput and scheduler delay remain unmeasured.

### Baseline

Ran the actual polling snapshot bf90c20 from an isolated Git archive with `go test -tags integration ./internal/handlers -run '^(TestLocalMeasure|TestPollMeter)$' -count=1 -timeout=3m -v`. Its local poller fixture used a 25-second stub and reported 20.92 ms readiness. Peak test process RSS was 42,744 KiB. The inherited single and batch tests call delivery functions directly, with no webhook intake or Blink. The two implementations have different boundaries. No relative speedup can be inferred.

| Baseline workload | Wall | CPU | Mongo commands | Telegram calls |
|---|---:|---:|---:|---:|
| Poller idle for 61 s | 61.006 s | 23.83 ms | 3 | 2 |
| 100 direct singles | 101.52 ms | 81.57 ms | 100 | 100 |
| 30 direct batches of ten | 93.92 ms | 67.23 ms | 30 | 300 |
| One broadcast of 100 | 493.61 ms | 143.11 ms | 220 | 101 |

Polling idle wire counts were 2,190 B sent and 9,771 B received by MongoDB client, plus 1,310 B sent and 280 B received by the Bot API client in that window. Wall time depends heavily on local contention.

## Provider facts and fit

- [Vercel Hobby terms §4](https://vercel.com/legal/terms) restrict the free tier to personal or noncommercial use. Confirm ownership, content rights, organization and revenue model. Commercial or monetized shortener operation is outside this conservative approval. [Fair use](https://vercel.com/docs/limits/fair-use-guidelines) excludes media hot-link hosting, proxies and unauthorized load tests. Copies remain on Telegram. This project uses functions for API and database work.
- [Go functions](https://vercel.com/docs/functions/runtimes/go) support one exported HTTP handler per file in api with a root go.mod. [Limits](https://vercel.com/docs/functions/limitations) include 2 GB, one vCPU, 300 s Hobby Fluid ceiling and 4.5 MB default request limit. The project specifies 60 s and uses smaller bodies. [Hobby allowances](https://vercel.com/docs/plans/hobby) include 1 million invocations, 4 active CPU hours, 360 GB-hours, 100 GB fast transfer and 10 GB fast origin transfer. [Daily cron precision](https://vercel.com/docs/cron-jobs/usage-and-pricing) is insufficient for individual timers.
- [QStash Free](https://upstash.com/pricing/qstash) lists 1,000 attempts/day including retries, 50 GB/month, 1 MB/message, ten schedules, seven-day delay, three-day DLQ and log retention, direct parallelism ten and named queue parallelism two. Limits may be soft. Treat them as planning ceilings. [HTTP publish](https://upstash.com/docs/qstash/api-reference/messages/publish-a-message) uses one initial delivery and three requested retries. Regular pending message retention beyond the scheduled delay is not used as a durability guarantee. [Vercel Queues](https://vercel.com/docs/queues/pricing) has seven-day maximum retention and separate operation charges. Its [quickstart](https://vercel.com/docs/queues/quickstart) did not establish a native Go push consumer for this code. No paid fallback or automatic upgrade is configured.
- [Atlas Free](https://www.mongodb.com/docs/atlas/reference/free-shared-limitations/) lists 0.5 GB storage, 100 operations/s, 500 connections, and 10 GB each direction per rolling seven days. The [Go driver](https://www.mongodb.com/docs/drivers/go/current/connect/connection-options/connection-pools/) monitors each server with two additional sockets per client. One primary pool of six plus three monitored nodes can use 12 sockets per warm process. Twenty processes could occupy 240 sockets and forty could occupy 480, before other clients. Count all projects and bots.

## Sizing estimates

Warm single retrieval measured 22.32 / 14.96 kB outbound to MongoDB / inbound from MongoDB and 2.81 / 0.66 kB to / from Telegram. With expiry including the callback, the corresponding totals were 40.92 / 27.40 and 5.84 / 1.19 kB. The model reserves 25 / 18 kB Mongo per delivery without expiry and 46 / 32 with expiry. Use decimal units. It counts one webhook per delivery, one daily callback per bot, one push per expiry, 48 or 85 commands per delivery, 25 or 45 ms CPU total, 2 GB for one second per invocation, 2 kB HTTP per invocation, and 4 or 7 kB transient storage over seven days. Reserve 20 ms CPU, 50 commands and 25 kB each way for quiet daily cleanup. Counters for busy cleanup, cold starts, menu registration, extra edits, export, TLS, long-lived files, indexes, sessions, unresolved rows and the provider control plane need separate allowance. HTTP is a planning proxy, not billable transfer telemetry.

| Webhooks/day | Expiry | Queue publishes / attempts per day | Invocations/30d | CPU h/30d | GB-h/30d | HTTP MB/30d | Mongo cmds/day | DB GB sent / received per 7d | Transient MB |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 100 | off | 0 / 1 | 3030 | 0.021 | 1.68 | 6.06 | 4850 | 0.018 / 0.013 | 2.8 |
| 100 | on | 100 / 101 | 6030 | 0.038 | 3.35 | 12.06 | 8550 | 0.032 / 0.023 | 4.9 |
| 1000 | off | 0 / 1 | 30030 | 0.208 | 16.68 | 60.06 | 48050 | 0.175 / 0.126 | 28 |
| 1000 | on | 1000 / 1001 | 60030 | 0.375 | 33.35 | 120.06 | 85050 | 0.322 / 0.224 | 49 |
| 10000 | off | 0 / 1 | 300030 | 2.083 | 166.68 | 600.06 | 480050 | 1.750 / 1.260 | 280 |
| 10000 | on | 10000 / 10001 | 600030 | 3.750 | 333.35 | 1200.06 | 850050 | 3.220 / 2.240 | 490 |

- The ideal one-bot ceiling is 999 single-stage expiries/day. At 1,000 and 10,000 expiries, **scaling is blocked** on this free scheduler. A conservative experimental target is 100/day. Two bots with 400 expiries each consume 802 attempts. A further 100 single-stage FloodWait deferrals, ten 800,000-second waits and twenty retries raise usage to 942 attempts and add 120 publications and 140 invocations. An additional 1,000-recipient broadcast needs at least 51 pushes before expansion overhead. Margin would fall to seven attempts. Reserve capacity for other consumers.
- At the model costs, each 100 additional one-stage deferred invocations/day adds 3,000 monthly invocations, about 1.67 GB-hours, 0.021 CPU hours at 25 ms each, and 6 MB of client HTTP. Provider retries add pushes without new publication. Use actual retry-path query counts during soak.
- The local 100-recipient broadcast used 654 / 401 kB Mongo and 74 / 19 kB Telegram. A linear 1,000-recipient approximation gives 13,640 Mongo commands, 6.54 / 4.01 MB Mongo, 7.03 CPU seconds and 0.056 GB-hours at 2 GB for 101.5 active seconds. Add expansion-only chunks, owner commands, report and failed sends. Pinning adds a mutation per successful recipient and service messages.
- With expiry off, the memory model allows about 21,600 daily invocations and CPU about 19,200. Cleanup can prune at most 1,000 finished delivery rows per day. At 10,000/day the unpruned backlog alone can grow by 9,000/day. Even the 100/day pilot can burst above Atlas limits. At 48 commands per warm delivery, two per second already use about 96 commands/s. Driver commands are an approximation. Sustainable hosted throughput is **NOT VERIFIED**. Keep usage below the smallest measured provider, retention and operational ceiling.
- Use free-only projects, check aggregate usage and alert by 80%. Verify billing settings before activation. QStash 402/412/429 emits a warning and leaves recoverable publication state. No local mechanism can enforce every shared account limit. Suspend optional traffic before exhaustion. A delivery beyond Telegram's deletion window can still fail permanently.
