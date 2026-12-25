# Schema, migration and rollback

This procedure is for a future owner-authorized migration. Never rehearse on live resources. Do not reconnect a test project to the original database.

## Version 1

The first authorized request opens a bounded Mongo client, checks the inherited comma-separated user buckets and singleton ban representation, and creates indexes. There is no automatic conversion of incompatible users. Verify a restore in a different database before cutover. A fresh empty database is appropriate for functional tests.

| Collection | Changes and retention |
|---|---|
| wh_meta | One bot, schema, ready marker, epoch and enabled switch, plus daily IST high-water date |
| wh_events | Primary key scoped by bot and logical work, payload until completion, generation and execution/publication checkpoints. Index next, actor/active/order, status/due and TTL purge |
| wh_effects | Per-operation intent, typed result and status, event lookup, TTL on terminal effects only. Confirmed response bodies removed on completion |
| wh_sessions | Per-actor lease, version and binary typed state including per-chat keys. Purge field only for inactive finite sessions |
| files | Existing codes and records read unchanged. New webhook records can use a deterministic string ID and a saved random suffix. Payload remains 7 lookup characters plus 15 suffix characters |
| delivery_requests and tasks | Event ownership, cursor, delivered IDs, settings and links, plus stable linked event. Index task status/link/deadline, event/status and status/finished_at |
| broadcast collections | Draft state, linked retry rounds, expansion cursor, last reservation, copy and pin outcome. Added draft and report retention indexes |
| settings, moderators, users, banned_users | Original document layout and indexes. Settings patch receipts live in wh_effects |
| pending_join_requests, force_join_links | Existing channel keys and compact timestamps. Added users.t index |
| service_locks | Original outgoing gate uses a maximum timestamp. The deployed app never acquires a polling lease |
| anime_generation_sessions, anime_link_deliveries | Original collection, destination, send attempt and owner review information |

After successful initialization the ready marker lets cold starts skip index creation and user layout checks. Restore indexes together with the database. An old index conflict stops initialization. Investigate on a copy, never drop an index automatically. The runtime does not consume MongoDB change streams. Driver monitoring sockets remain a source of network traffic while an instance is alive.

### Additive fields from verification 1

Schema 1 stays compatible with existing rows. New counters default to zero when absent. No backfill or index removal is required.

- wh_events.failures counts actual error deferrals separately from attempts. Do not derive it from historical attempts.
- wh_effects retains safe rejection labels and membership positions keyed by chat and member within the bound bot database. The latter expire after 15 days via the purge index. Retain these rows during recovery.
- broadcast_drafts records event, recipient_count and presented_at. A displayed draft is eligible for pruning after 24 hours. Older rows without an event use creation time. An event-linked unpresented draft needs recovery or explicit review.
- banned_users.moderation_version arbitrates promotion and ban concurrency. Keep this field with the singleton.

Before reverting application code, pause ingress, settle active leases and preserve all journals. Older webhook versions can ignore added fields but do not enforce these fixes. Avoid mixed writers during rollback. Restoring a pre-audit snapshot alone would lose intervening operation receipts.

### Final verification changes

The client enforces primary reads with majority read and write concern. Use a replica set that supports these operations and transactions. A delayed expiry now checks the stored deadline again. Leave linked tasks and all event generations intact. A terminal broadcast interruption can leave a job in review with a failure classification. Preserve recipient rows and inspect the associated event before taking any action. The changes require no schema rewrite or version increment.

The isolated migration exercise linked an original-format pending task twice, checked only one publication, paused the binding, rejected a callback and a webhook, retired the epoch, rejected the retired ticket and recovered the same task once. The legacy file record remained unchanged. This exercise did not transfer a live Telegram registration or start a production poller.

## Cutover checklist

1. Export configuration securely and take a restorable database backup. Inventory the exact old bot ID, allowed updates, links destination, storage access, active deliveries, uncertain sends, drafts, jobs, pending joins, retry gates and anime sessions. Rehearse with synthetic equivalents. Use a dedicated release origin.
2. Verify the new binary, schema and dependency checks on a disposable database first. Check the six API routes, real signed queue callback latency and quotas. Use a separate authorized test bot for live acceptance.
3. Freeze new owner workflows, finish or cancel old RAM-only prompts and drain broadcast and delivery workers. Stop the poller and all replicas before connecting any new writer. Record the final read position, job statuses, message IDs, deadlines, settings snapshots and server FloodWait gate. Take the final consistent backup. Telegram cannot replay updates already acknowledged by the old poller.
4. Restore into the new isolated database with IDs and UTC timestamps intact. Keep the prior database offline. Verify counts, sample links and bucket compatibility. Resolve partial, processing, unknown or sending records from Telegram evidence. Do not copy an uncertain send into a fresh pending job. Do not run both implementations over the same logical backlog.
5. The bridge accepts pending task rows with ObjectID primary keys, a real BSON deadline, no linked event and no uncertain after_sending flag. It assigns one deterministic event per task and retry round. Keep every message ID. Review custom primary keys, interrupted tasks, unknown sends, and jobs outside queued, preparing or retry_requested manually. Drain old processing broadcasts first. Do not reset recipient states in bulk. Existing pending anime sessions can be reopened through /anime, with the original channel selected where required.
6. Enable the new binding on the stable origin. Register the single daily schedule. Run the bounded recovery command until each eligible row is linked once. Confirm queue receipts, remaining unresolved records and gate deadlines. Configure menus and explicitly register the webhook per README. Never drop pending updates. Monitor getWebhookInfo, owner controls, confirmation counts, callback delays and failure states.

## Recovery

Run these from a trusted checkout with the correct environment. The numeric bot ID argument prevents accidental selection by name.

```sh
go run ./cmd/admin info "$BOT_ID"
go run ./cmd/admin recover "$BOT_ID"
curl -fsS -X POST -H "Authorization: Bearer $MAINTENANCE_SECRET" "$PUBLIC_ORIGIN/api/recover"
```

The two recovery commands are alternatives. Check the following read-only queries in the isolated bot database. Avoid exporting payloads, raw responses or credentials to logs.

```javascript
db.wh_events.find({status:{$in:["ambiguous","dead"]}},{kind:1,status:1,finished:1}).limit(20)
db.wh_events.find({next:{$lte:new Date()}},{kind:1,publication:1,next:1}).sort({next:1}).limit(20)
db.wh_effects.find({state:{$in:["sending","ambiguous"]}},{method:1,state:1,updated:1}).limit(20)
db.tasks.find({status:{$in:["unknown","failed","permanent_failure","exhausted"]}},{status:1,deadline:1}).limit(20)
db.broadcast_jobs.find({status:{$in:["review","report_unconfirmed","retryable"]}},{status:1,counts:1}).limit(20)
```

Investigate missing provider receipts, dead-letter entries and quota resets before recovery. Wait for lease expiry if necessary. Do not mutate a confirmed effect or simply delete its event. For an uncertain anime send use the owner review panel after inspecting the exact destination link. For other ambiguous outcomes stop automated replay, reconcile IDs against the destination, preserve the evidence, and do a case-specific repair on a copy. There is no generic safe resend action. A new epoch invalidates old tickets. Changing the epoch requires a controlled binding update and republishing outstanding intents after the old writers have drained.

## Rollback

1. Freeze owner commands. Inventory pending webhook events and allow ready work to finish. Keep Telegram delivering to the webhook until you are ready to stop accepting work.
2. Run `go run ./cmd/admin pause "$BOT_ID"`. Pause the daily schedule. The binding rejects new executions, including signed old tickets. Wait beyond the function limit and the 90-second lease. Confirm no active invocations. Unprocessed updates arriving during this period should receive HTTP 503.
3. Snapshot the webhook database and configuration again. Reconcile all accepted update IDs manually or let the webhook finish them in a controlled drain. A 2xx webhook response removes that update from Telegram's pending queue. Restarting polling alone does not recover accepted events.
4. Run `go run ./cmd/admin rollback "$BOT_ID"` and inspect info. It removes only the configured matching URL and keeps pending updates. Disable the deployment and revoke the webhook project's database access. Never unpause the stale binding against a restored poller.
5. Restore to a separate rollback database with completed file, setting and moderation changes, current FloodWait deadline, confirmed pending expiry IDs and original timestamps. Transfer each unfinished task once. Retain the webhook snapshot and journals separately. Never queue ambiguous sends or already-copied recipients as fresh. Do not let the old cleanup worker touch unresolved webhook records. Validate legacy readers on the rollback copy.
6. Start one original polling instance only after webhook removal and ownership transfer. Verify the lease, user commands, deep links, task deadlines and no overlapping processing. Keep all backups until owner reconciliation is complete. Rollback requires supervision. No destructive down migration is provided.
