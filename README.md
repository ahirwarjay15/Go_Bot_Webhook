# Go_Bot_Webhook

**READY FOR ISOLATED TEST DEPLOYMENT** · [Final review](docs/RELEASE.md) · [Measured performance and free-tier limits](docs/CAPACITY.md) · [24–48 hour test procedure](docs/SOAK.md)

Production migration is on hold pending live evidence and a separate decision. Use a negative SOURCE_CHANNEL_ID for an approved test channel. Use HTTPS for token-bearing shortener providers. Generic shortener discovery stays on the configured origin. Set a provider’s exact API hostname if it differs from its website.

Experimental Telegram file bot for Vercel Go functions. The original polling application has no runtime role here. The inherited Go import path is local to this module. The entrypoints are in api/. No webhook or schedule is installed during builds or requests.

**[First independent audit and results](docs/AUDIT.md) · [Full command matrix](docs/COMMANDS.md)**

The audit covers synthetic Telegram and scheduler fixtures, MongoDB transactions and local Vercel packaging. Live provider acceptance remains open.

Read [architecture](docs/ARCHITECTURE.md), [initial parity inventory](docs/PARITY.md), [migration and rollback](docs/OPERATIONS.md), [capacity model](docs/CAPACITY.md) and [original migration checks](docs/RESULTS.md) before enabling anything. Use an isolated test bot and synthetic media first.

## Prepare an isolated deployment

1. Use a separate GitHub repository and Vercel project for each test bot. Keep the production poller and its database, tokens and channels outside the project. Use a personal noncommercial project only on Hobby.
2. Create an empty MongoDB replica set database with its own least-privilege readWrite user, TLS and restricted network access. Transactions are required. Use a trusted network path that can reach the cluster. Verify Atlas IP access with your deployment environment before committing to a free plan. Do not expose a database to all IPs for convenience.
3. Create a separate test bot through BotFather and private test storage channel. Give it the read and posting rights needed for copies. For Force Sub and join requests, make the bot an admin with invite rights. Configure the links channel via /anime or /link_channel with posting permission. Use only disposable test data.
4. Create a free QStash EU project (the default QStash endpoint) with usage limits enabled. Get the publish token and both signing keys. Reserve the stable HTTPS Vercel project origin. Use a hostname without paths, trailing slash, query or redirects.
5. Copy .env.example to .env for local commands. Set BOT_ENV=test, BOT_TOKEN, OWNER_IDS (comma-separated positive IDs), SOURCE_CHANNEL_ID, MONGODB_URI, MONGODB_DB_NAME, PUBLIC_ORIGIN and the three QSTASH values. FORCE_JOIN_CHANNELS is optional. Generate independent values for TELEGRAM_WEBHOOK_SECRET, MAINTENANCE_SECRET and WEBHOOK_EPOCH using three runs of `openssl rand -hex 32`. Keep the epoch stable across ordinary deploys. Never reuse the secrets in another project. The epoch travels in scheduler payloads, so it is not a credential.
6. In Vercel, import **Go_Bot_Webhook**, select main, repository root, Other framework, Fluid Compute and the default build. Configure the variables only for the isolated project's stable deployment. Use the nearest available region to MongoDB. Ensure the Telegram, daily and task routes can accept provider requests without a Vercel login page. Preview execution is refused. A live environment later requires BOT_ENV=production and VERCEL_ENV=production. Explicit local administrative use in that case requires ALLOW_PRODUCTION_ADMIN=yes.
7. After deployment, export the test environment in your shell and set BOT_ID to the numeric prefix of the test token. Verify the routes and create exactly one daily schedule.

```sh
curl -fsS "$PUBLIC_ORIGIN/api/health"
curl -fsS -H "Authorization: Bearer $MAINTENANCE_SECRET" "$PUBLIC_ORIGIN/api/ready"
go run ./cmd/admin daily-body "$BOT_ID"
```

In the QStash dashboard create an HTTP POST schedule to the exact PUBLIC_ORIGIN followed by /api/daily. Use UTC cron `30 22 * * *` (04:00 next morning in India), application/json and the daily-body command's JSON output. Use three retries. Keep the two scheduler keys synchronized when rotating. The daily target uses the same signed HTTP verification as /api/task. No other recurring trigger is needed.

8. Check the test bot ID and destination. The following commands have external effects. Run them only on an authorized test bot after the preceding checks.

```sh
go run ./cmd/admin info "$BOT_ID"
go run ./cmd/admin menus "$BOT_ID"
go run ./cmd/admin set "$BOT_ID"
go run ./cmd/admin info "$BOT_ID"
```

Registration refuses an existing different URL, keeps pending updates, and subscribes to message, callback_query, chat_join_request and chat_member. Menu setup uses the original owner and public lists. Check actual Telegram delivery, /settings, a small batch, expiry, After Delete and a controlled redeployment before considering any migration. No Vercel or Telegram credentials are needed for automated tests.

## Development

Use Go 1.27.5. Export BOT_ENV=test before running the loopback-only local server. Local /api/ready and /api/recover use the maintenance bearer secret. Webhook traffic uses the Telegram header. Local tests substitute the queue and Telegram transport.

```sh
go mod download
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -ldflags="-s -w" ./...
BOT_ENV=test go run ./cmd/local
```

For integration tests start a fresh disposable MongoDB 7 replica set named local at 127.0.0.1 port 27099 as in .github/workflows/ci.yml. Never point that address at a real database. The original measurement tests include simulated polling and run for roughly 90 seconds. Integration-tag code must never be part of the deployment.

```sh
go test -race -tags integration ./... -count=1 -timeout=5m
go test -tags integration ./internal/webhook -count=1 -v
TOOLS=$(mktemp -d)
npm install --prefix "$TOOLS" --ignore-scripts @vercel/go@42.0.1 @vercel/build-utils@15.17.0
NODE_PATH="$TOOLS/node_modules" node Tests/verify-vercel.cjs
```

The CI workflow runs checks only. It does not register bots or publish to Vercel. Disable automatic deployments on the project if manual release approval is required.

Legacy databases are never reset at runtime. Historical versions accepted `LEGACY_MONGODB_DB_NAME` and revoked invites and cleared whole collections. Any future migration or backup plan requires separate operator review.
