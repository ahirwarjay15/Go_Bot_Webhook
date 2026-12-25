# Changed files

This list covers 77 paths relative to the original experimental snapshot bf90c20. Moves are listed as separate deletion and addition entries.

- Replaced container, service and polling startup with Vercel functions, a loopback server, owner tools and test-only fixtures.
- Ported dispatcher groups, storage access, actor state, broadcasts, anime continuation and expiry to bounded requests. Added signatures, conditional claims, MongoDB checkpoints and delayed HTTP publication.
- Updated CI, builder verification, dependency lock files, unit and replica-set tests. The original module import path stays in use.
- Replaced polling setup documentation with an operator guide, inventory, parity matrix, estimates and measured results.

| Change | Repository path |
|---|---|
| Removed | `.dockerignore` |
| Updated | `.env.example` |
| Updated | `.github/workflows/ci.yml` |
| Removed | `.github/workflows/generate-go-sum.yml` |
| Updated | `.gitignore` |
| Added | `.vercelignore` |
| Removed | `Dockerfile` |
| Updated | `README.md` |
| Added | `api/daily.go` |
| Added | `api/health.go` |
| Added | `api/ready.go` |
| Added | `api/recover.go` |
| Added | `api/task.go` |
| Added | `api/telegram.go` |
| Added | `cmd/admin/main.go` |
| Added | `cmd/bot/lifecycle_test.go` |
| Removed | `cmd/bot/main.go` |
| Updated | `cmd/bot/main_test.go` |
| Added | `cmd/local/main.go` |
| Removed | `deploy/file-bot.service.example` |
| Added | `docs/ARCHITECTURE.md` |
| Added | `docs/BASELINE.md` |
| Added | `docs/BUDGET.md` |
| Added | `docs/CHANGES.md` |
| Added | `docs/OPERATIONS.md` |
| Added | `docs/PARITY.md` |
| Added | `docs/RESULTS.md` |
| Added | `entry/bridge.go` |
| Added | `entry/entry.go` |
| Updated | `go.mod` |
| Updated | `go.sum` |
| Updated | `internal/database/connection.go` |
| Updated | `internal/database/files.go` |
| Updated | `internal/database/users.go` |
| Updated | `internal/database/users_test.go` |
| Updated | `internal/fsm/memory.go` |
| Updated | `internal/handlers/admin.go` |
| Updated | `internal/handlers/anime.go` |
| Updated | `internal/handlers/anime_channel.go` |
| Updated | `internal/handlers/anime_delivery.go` |
| Updated | `internal/handlers/batch.go` |
| Updated | `internal/handlers/broadcast.go` |
| Updated | `internal/handlers/broadcast_test.go` |
| Updated | `internal/handlers/direct_settings.go` |
| Updated | `internal/handlers/file.go` |
| Updated | `internal/handlers/misc.go` |
| Updated | `internal/handlers/parity_test.go` |
| Updated | `internal/handlers/settings_callbacks.go` |
| Updated | `internal/handlers/settings_common.go` |
| Updated | `internal/handlers/settings_input.go` |
| Updated | `internal/handlers/settings_render.go` |
| Updated | `internal/handlers/shortener.go` |
| Updated | `internal/handlers/start.go` |
| Added | `internal/handlers/worker_fixture.go` |
| Updated | `internal/services/command_names_test.go` |
| Updated | `internal/services/delivery.go` |
| Updated | `internal/services/delivery_blink.go` |
| Updated | `internal/services/delivery_blink_test.go` |
| Updated | `internal/services/flood_test.go` |
| Removed | `internal/services/polling_lease.go` |
| Added | `internal/services/polling_lease_fixture.go` |
| Updated | `internal/services/polling_lease_test.go` |
| Updated | `internal/services/services_test.go` |
| Updated | `internal/services/text_format_test.go` |
| Updated | `internal/services/tg_helpers.go` |
| Updated | `internal/services/tg_helpers_test.go` |
| Added | `internal/services/worker_fixture.go` |
| Added | `internal/webhook/effects.go` |
| Added | `internal/webhook/engine.go` |
| Added | `internal/webhook/http.go` |
| Added | `internal/webhook/http_test.go` |
| Added | `internal/webhook/integration_test.go` |
| Added | `internal/webhook/qstash.go` |
| Added | `internal/webhook/recovery.go` |
| Added | `internal/webhook/router.go` |
| Added | `scripts/verify-vercel.cjs` |
| Added | `vercel.json` |
