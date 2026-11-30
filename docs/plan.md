# Implementation plan

Goal: turn Toyoko from a mock-data UI into a working "Argo CD for Docker": it watches a Git repo, compares each app's `compose.yaml` with what is running in Docker, shows the diff, and syncs on request (or automatically).

## Where we are (2026-11-30)

- **Web:** the full "sticker desk" UI exists (Applications, App detail with resource map / list / container drawer, Sync dialog, New app dialog, Repositories, Settings, themes, mascot). Everything reads from `web/src/services/mockData.ts`. TanStack Query, Zustand, xterm and uPlot are installed but not used yet.
- **Server:** `server/main.go` only has `GET /api/health` (Docker ping). No packages, no config, no tests.
- **Data model to match:** `web/src/types/app.types.ts` (`Application`, `Service`, `Container`, `SyncPlan`, `SyncEntry`).

## Assumptions (confirm before Phase 2)

1. **One Git repo, many apps.** Each app is a folder in that repo with a `compose.yaml` (the mock uses `apps/shop`, `apps/metrics`, …). Multiple repos can come later.
2. **Docker Compose semantics.** "Sync" means: run what `docker compose up` would do for that folder. Two options:
   - **A. Shell out to `docker compose`** (`-p <app> -f <path>/compose.yaml up -d`). Least code, exact Compose behaviour, needs the Compose plugin on the host.
   - **B. Parse compose with `compose-go` and drive the Docker SDK ourselves.** Full control and better progress events, but we re-implement Compose ordering, networks and volumes.
   - Recommendation: **A for syncing, compose-go only for reading/diffing** (Phase 3). Revisit B only if A blocks a feature.
3. **Ownership via labels.** Containers belong to an app through the standard `com.docker.compose.project=<app>` label, so status works even for containers Toyoko didn't start.
4. **Storage:** a small SQLite file (or a JSON file) for apps, settings and sync history. No external DB.
5. **Single user, localhost** until Phase 7 adds auth. Server binds to `127.0.0.1`.

---

## Phase 0 — Backend skeleton

Make the server match `docs/goodpractise.md` before adding features.

- Split `main.go`: `internal/api` (handlers, JSON helper, error shape `{"error": "..."}`), `internal/docker` (small interface over the moby client), `internal/config`.
- `http.Server` with `ReadHeaderTimeout`/`ReadTimeout`/`IdleTimeout`, graceful shutdown via `signal.NotifyContext`, bind `127.0.0.1:8080`.
- `log/slog` instead of `log`.
- Fake Docker interface + `httptest` test for `/api/health`.
- Add a `server` entry to `.claude/launch.json`.

**Done when:** `gofmt -l . && go vet ./... && go test ./...` pass; Ctrl-C shuts down cleanly; health test covers "Docker down → 503".

## Phase 1 — Read-only live status (no Git yet)

Show real containers in the existing UI.

- `GET /api/apps` and `GET /api/apps/{id}`: group running containers by the compose project label into `Application → Service → Container`, map Docker state/healthcheck to `Health`.
- `GET /api/containers/{id}` for the details drawer (image, ports, restart count, started at).
- Web: `src/api/` with a typed `fetchJson` (throws on non-2xx, passes `signal`) and `queryOptions()` factories; replace `mockData` imports in `AppRoutes`, `ApplicationsPage`, `AppDetailPage` with queries. Loading and error states for each.
- Fields Git owns (`revision`, `target`, `plan`, `branch`) come back empty and the UI shows "unknown" for them.

**Done when:** starting a compose project on the host makes it appear in the UI with correct health; stopping a container flips its chip to degraded after refetch. Mock data is only used by nothing (delete or keep for tests — decide then).

## Phase 2 — Git source + app registry

- Config/settings for the repo URL, branch, and auth (deploy key / token, stored server-side only, never sent to the browser).
- Clone/fetch into a local work dir (`go-git` or `git` CLI — pick in this phase, flag trade-off) on a poll interval (default 3 min) plus a manual "refresh" endpoint.
- App registry in storage: `POST /api/apps` (name, path, branch) wired to `NewAppDialog`, validate that `<path>/compose.yaml` exists at the target commit. `DELETE /api/apps/{id}` (doesn't touch containers).
- `GET /api/repositories` wired to `RepositoriesPage` (url, branch, head commit, last fetch, error).
- `revision` = commit last synced (from storage), `target` = repo HEAD.

**Done when:** adding an app from the dialog persists across restarts; a new commit on the branch shows up as a new `target` within one poll.

## Phase 3 — Diff (out-of-sync detection)

- Parse the target `compose.yaml` (compose-go), compare to running containers per service: image/tag, env (keys only in UI), ports, command, missing/extra services.
- Produce `SyncPlan` (`changes`, `diff` lines from the git diff of the compose file between `revision` and `target`, `order` from `depends_on`).
- `Status` gains `outofsync`; Applications page filters and counts use it.

**Done when:** table-driven tests cover image change, new service, removed service, env change, no change. Changing an image tag in the repo makes the app show "out of sync" with the right plan in `SyncDialog`.

## Phase 4 — Manual sync

- `POST /api/apps/{id}/sync` with `{pull, prune, dryRun}` (matches the dialog checkboxes). Runs `docker compose pull`/`up -d [--remove-orphans]` at the target commit in a per-app lock (one sync at a time per app).
- Sync history table → `SyncEntry` list; `GET /api/syncs?app=` wired to `ActivityList`.
- Progress: stream sync output over SSE or WebSocket; UI shows `progressing` and the log, then invalidates app queries on finish.
- Dry run returns the plan without touching Docker.

**Done when:** syncing `shop` in a local test repo upgrades the image, writes a history entry with the new revision, and a failed `up` is recorded as failed with its output visible.

## Phase 5 — Auto sync + live updates

- Per-app `method: auto|manual` toggle (stored). Auto apps sync when a new target commit is fetched and the plan is non-empty.
- Backend subscribes to Docker events (`/events`, filtered by compose label), fans out over one WebSocket `GET /api/events`; web calls `setQueryData`/`invalidateQueries` instead of polling.
- Backoff when auto-sync keeps failing (don't retry the same broken commit in a loop).

**Done when:** pushing a commit to an auto app deploys it without clicks; killing a container updates the UI within ~2 s without a page refresh. Tests run with `-race`.

## Phase 6 — Container tools: logs, stats, terminal

- Logs: `GET /api/containers/{id}/logs?follow=` streamed (stdcopy demux for non-TTY), replaces `workerLogs` in `ContainerDetails` (the "follow" toggle already exists).
- Stats: streaming stats → CPU %/memory in a uPlot sparkline (ring buffer outside React).
- Terminal: exec WebSocket + xterm (fit addon, resize → `ContainerExecResize`), lazy-loaded. Origin check on upgrade.
- Container actions: restart / stop.

**Done when:** each stream closes on the server when the drawer closes (no leaked goroutines — check with a test); StrictMode doesn't open two sockets.

## Phase 7 — Security and packaging

- Auth (single admin password or reverse-proxy header auth — decide here) required for sync, actions, exec and settings. CSRF/Origin checks.
- Serve `web/dist` from the Go binary (`embed`), one Dockerfile, example `compose.yaml` for running Toyoko itself, README with the Docker-socket warning.
- CI: backend checks + `pnpm lint && pnpm build`.

**Done when:** `docker compose up` of Toyoko gives a working dashboard behind a login; CI is green.

---

## Out of scope for now

Multiple hosts, multiple repos per instance, Helm/K8s, secrets management (SOPS etc.), rollback to arbitrary commits (could follow Phase 4 cheaply), notifications.

## Open questions

1. Is the one-repo / folder-per-app layout right, or should each app have its own repo URL?
2. OK to depend on the `docker compose` CLI on the host (option A)?
3. `go-git` vs `git` CLI — any preference?
4. SQLite or a plain JSON file for storage?
