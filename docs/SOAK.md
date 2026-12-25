# Isolated deployment and 24–48 hour test procedure

**Live result — NOT VERIFIED.** A separate test bot, approved test accounts and channels, credentials and a test deployment are required. No project or webhook is created by these instructions until an operator executes them. Use synthetic content and test-only recipients. Exclude all production destinations, data, backup channels and credentials.

## Before the clock starts

- [ ] Review [release decision](RELEASE.md), [capacity](CAPACITY.md) and [recovery](OPERATIONS.md). Record the revision. Verify provider eligibility, published free quotas and no metered upgrades. Stop if the project is monetized or eligibility is uncertain.
- [ ] Use the [README](../README.md) setup with a separate GitHub deployment project. Select Other, repository root, stable HTTPS origin and a region close to the test database. Confirm SHA-256 Git checkout, Go 1.27.5, six endpoint packages and 60-second limits. No scheduled preview builds or preview credentials.
- [ ] Create an empty replica set database, narrow credentials and restricted networking for the test app only. Use distinct secrets for each bot. Store the negative test storage chat ID in SOURCE_CHANNEL_ID. Use a separate test links destination. Check approved recipients against the entire database before any broadcast.
- [ ] Use a trusted shell with the same isolated environment exported, no command tracing and no persistent output of secrets. BOT_ID must be the independently verified numeric ID of the approved test bot. If info shows an existing unrelated registration, stop.

```bash
set -eu
set +x
test "$BOT_ENV" = test
test "$BOT_ID" = "${BOT_TOKEN%%:*}"
test "$PUBLIC_ORIGIN" != ""
go run ./cmd/admin info "$BOT_ID"
curl -fsS "$PUBLIC_ORIGIN/api/health"
curl -fsS -H "Authorization: Bearer $MAINTENANCE_SECRET" "$PUBLIC_ORIGIN/api/ready"
for route in telegram task daily recover; do
  code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST -d '{}' "$PUBLIC_ORIGIN/api/$route")
  test "$code" = 401
done
go run ./cmd/admin daily-body "$BOT_ID"
```

- [ ] In QStash configure exactly one daily POST, JSON body from daily-body, exact origin plus /api/daily, cron `30 22 * * *` UTC and three retries. Verify both signing keys. Check that the signed delivery will reach the stable domain without redirects, deployment login or a proxy rewriting the body.
- [ ] Explicitly activate the approved test bot only. No pending updates may be dropped.

```bash
test "$BOT_ENV" = test
test "$BOT_ID" = "${BOT_TOKEN%%:*}"
go run ./cmd/admin menus "$BOT_ID"
go run ./cmd/admin set "$BOT_ID"
go run ./cmd/admin info "$BOT_ID"
```

Require registered and matches true. Record pending count and last error time. Repeat these safety checks after each manual redeploy. Never set a new webhook just to warm the function.

## Test windows

| Window | Exercise | Pass evidence |
|---|---|---|
| 0–2 h | Verify greeting and invalid links as a public user. Run every [command row](COMMANDS.md) as allowed and denied users, direct values and prompts. Repeat legacy spellings, hidden commands and contextual /done. Toggle settings, reopen pages, touch a superseded keyboard, then cancel after a restart | Public and owner menus, rejected owner-only actions, no changes on page open, correct entities, captions, UTF-16 emoji, Back navigation, success prompts, and no credentials in exports |
| 2–5 h | Collect documents, photos and videos with captions. Exercise /file, range /batch, a ten-item batch and synthetic original-format links. Compare Blink off and on. Set timers to 2, 5, 15, 60 and 1440 minutes, including two overlapping deadlines. Change settings immediately after one delivery | Match IDs, media type, quality, copy order, keyboard and links. Save last copy time, task deadline, publication ID, claim time, deletion acknowledgement and restore outcome. Verify snapshot behavior and no premature or repeated deletion |
| 5–8 h | Test an approved private channel, public channel and group, normal and request membership. Join, approve, verify, revoke rights and use repair. Configure /anime via picker and forward. Deny posting then restore it. Change /link_channel after collection begins | Confirm required rights, custom buttons, animation and repair. Check duplicate file suppression per collection, distinct subsequent collection, old destination snapshot and approved Post Bot callback labels. Cancel one queued generation |
| 8–12 h | Confirm a small broadcast and pin broadcast to approved fixtures. Include one consenting blocked recipient. Cancel another after the first reservation and request a normal file concurrently. Exercise /stats, moderation, small exports and a trusted HTTPS test shortener | Reconcile every recipient against the report, pin outcomes and skipped accounts. No post-cancel reservations. No duplicate confirmed sends or leaked provider token |
| 12–18 h | Redeploy with an open settings prompt and a pending expiry, retaining the same epoch. Exercise signed redelivery of an already completed test ticket via the provider if available. Check local fault cases below. Pause and resume only in the isolated project with no near-term deadlines | Prompt resumes, previously issued tickets work once, stale generations have no effect, pause returns 503 and bounded recovery drains due intents |
| 18–24 h | Leave the app idle for at least one uninterrupted hour outside a due task or daily trigger. Compare Vercel request logs, QStash usage and Atlas counters before and after. Verify a 04:00 IST maintenance cycle. Review cost and redacted errors every two hours during active testing | No application polling or synthetic pings. Identify driver heartbeats separately. One cleanup marker per IST day, retained unresolved events, no growing overdue backlog |
| 24–48 h | Continue until the 1440-minute trial and at least one daily boundary have completed. Repeat slowest normal cases. Keep load generation on loopback unless separately authorized by the host. Rehearse rollback against a separate synthetic restore | Record cold and warm sample counts, p50/p95 and p99 only with sufficient samples, min/max deadline lateness, CPU, GB-hours, requests, attempts, database storage, connections and transfer. Reconcile every unfinished operation |

## Safe fault exercises

Run these only on the disposable loopback replica set described in the README. Avoid causing a real Telegram 429 or exhausting a hosted quota.

```bash
go test -race -tags integration ./internal/webhook -count=1 -timeout=5m \
  -run '^Test(Release.*|FloodDurations|InterruptedReceipts|OrphanedPublications|PublicationFailureCancelled|CrashBeforeSendReceipt|AfterDeleteDeferredAndAmbiguous|QStashPublishWire)$'
```

For a live pause drill, verify the test ID again, pause daily delivery, then run the following from the same test shell. A paused project may still have in-flight operations. Wait for those to drain before changing the epoch or credentials.

```bash
test "$BOT_ENV" = test
test "$BOT_ID" = "${BOT_TOKEN%%:*}"
go run ./cmd/admin pause "$BOT_ID"
test "$(curl -sS -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $MAINTENANCE_SECRET" "$PUBLIC_ORIGIN/api/ready")" = 503
go run ./cmd/admin resume "$BOT_ID"
go run ./cmd/admin recover "$BOT_ID"
go run ./cmd/admin info "$BOT_ID"
```

Resume the isolated schedule. Use the [bounded status queries](OPERATIONS.md#recovery) and review actual task rows. Redact IDs and payloads from shared reports.

## Stop and exit criteria

Stop at any unauthorized action, early deletion, confirmed duplicate, cross-bot traffic, unexpected cost, unexplained missing acknowledgement, unbounded backlog, or evidence of a secret in logs. Pause intake, preserve evidence, reconcile receipts and follow [rollback](OPERATIONS.md#rollback). Stop optional load at 80% of a provider allowance. Never reset an uncertain send to pending without owner evidence.

Approval requires every checklist item to have evidence, no open critical or high issue, measured capacity with headroom, successful recovery and rollback, documented owner acceptance of residual limits, and an explicit separate migration decision. A 24-hour run is insufficient when the long timer was started after hour zero. Remove the sandbox webhook with the rollback command after the exercise, preserving pending updates. Retire its schedule and revoke test credentials.
