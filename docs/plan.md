# Implementation plan

Goal: Toyoko is a GitOps CD tool for Docker Compose ("Argo CD for Docker"). It watches a Git repo, compares each app's `compose.yaml` with what is running on your servers, shows what is out of sync, and deploys on request or automatically. It is **not** a CI tool: tests and image builds belong in GitHub Actions (or similar).

## Where we are (2026-12-03)

- **Web:** the full "sticker desk" UI exists (Applications, App detail with resource map / list / container drawer, Sync dialog, New app dialog, Repositories, Settings, themes, mascot). Everything reads from `web/src/services/mockData.ts`. TanStack Query, Zustand, xterm and uPlot are installed but not used yet.
- **Toyoko server:** `toyoko/toyoko/toyoko-server` serves `/api/health`, `/api/apps`, `/api/apps/{id}` and `/api/containers/{id}` from the local Docker (Phases 0–1 done).
- **Toyoko agent:** `toyoko/toyoko/toyoko-agent` is a stub until Phase 6.
- **Data model to match:** `web/src/types/app.types.ts` (`Application`, `Service`, `Container`, `SyncPlan`, `SyncEntry`).

---

## How it works

### Architecture: one server, one agent per VPS

```
                 [ Toyoko server ]   ← web UI + API + database + Git webhook
                  ▲      ▲      ▲
       WebSocket  │      │      │   (agents connect OUT to the server)
                  │      │      │
           [agent]    [agent]    [agent]     one small Go binary per VPS
              │          │          │
        docker.sock docker.sock docker.sock
```

- **Toyoko server** (central): serves the UI, stores apps / nodes / sync history, receives Git webhooks, decides what is out of sync, and tells agents what to do.
- **Toyoko agent** (one per VPS): the only part that touches Docker. It pulls the Git repo on its own machine, runs `docker compose`, streams container status, events, logs and stats back to the server.
- Agents connect **outbound** to the server over a WebSocket, so a VPS needs no open inbound ports. If the server goes down, apps keep running.
- **Single-machine mode:** the server has a built-in "local" agent. Phases 0–5 are built and tested on one machine this way; Phase 6 splits the agent into its own binary. The Docker and Git code lives behind a `node` interface from day one so the split is a move, not a rewrite.

### What a deployable app looks like

- **A compose file is required.** Each app is a folder in the Git repo with a `compose.yaml`.
- Supported:
  1. **Prebuilt images** (`image: myorg/api:1.9.0`). Deploy = `docker compose pull` + `up -d`. A new version is a commit that changes the tag (usually made by CI after it builds and pushes the image).
  2. **Build on the server** (`build: .` + Dockerfile in the repo). Deploy = `docker compose up -d --build`. Any commit touching the folder can redeploy.
- Not supported: Dockerfile-only repos, auto-detected source builds (buildpacks / Nixpacks), building images centrally.

### From git push to running containers

```
git push
  → GitHub webhook to the server (instant)  — or a slow poll as backup
  → server fetches the repo, reads the new commit
  → for each app: desired (compose.yaml at target commit) vs actual (agent reports)
  → different? → "out of sync" in the UI
  → sync (button, or automatic for auto apps):
       server tells the app's agent: "deploy apps/shop at commit e12d9b7"
       agent: git checkout e12d9b7 → docker compose -p shop pull / build → up -d
       agent streams output back → server records the sync in history
```

Containers belong to an app through the standard `com.docker.compose.project=<app>` label, so status works even for containers Toyoko didn't start.

---

## Phases

### Phase 0 — Backend skeleton

- Split `main.go`: `internal/api` (handlers, JSON helper, `{"error": "..."}` shape), `internal/node` (Docker + Git behind an interface), `internal/config`.
- `http.Server` with timeouts, graceful shutdown (`signal.NotifyContext`), bind `127.0.0.1:8080`, `log/slog`.
- Fake node for tests; `httptest` test for `/api/health`.
- `server` entry in `.claude/launch.json`.

**Done when:** `gofmt -l . && go vet ./... && go test ./...` pass; Ctrl-C shuts down cleanly; health test covers "Docker down → 503".

### Phase 1 — Live status on the local machine (read-only)

- `GET /api/apps`, `GET /api/apps/{id}`: group containers by compose project label into `Application → Service → Container`; map Docker state / healthcheck to `Health`.
- `GET /api/containers/{id}` for the details drawer.
- Web: `src/api/` with typed `fetchJson` (throws on non-2xx, passes `signal`) and `queryOptions()` factories; replace `mockData` in pages with queries; loading and error states.
- Git fields (`revision`, `target`, `plan`, `branch`) are empty and shown as "unknown".

**Done when:** a compose project started by hand appears in the UI with correct health; stopping a container flips it to degraded after refetch.

### Phase 2 — Git source + app registry

- Settings: repo URL, branch, credentials (deploy key or token, server-side only, never sent to the browser).
- Fetch the repo on webhook (`POST /api/webhooks/git`, signature checked) and on a slow poll (default 5 min).
- App registry in storage: `POST /api/apps` (name, path, branch) wired to `NewAppDialog`, validated that `<path>/compose.yaml` exists. `DELETE /api/apps/{id}` (doesn't touch containers).
- `GET /api/repositories` wired to `RepositoriesPage` (url, branch, head commit, last fetch, last error).
- `revision` = commit last synced, `target` = repo HEAD.

**Done when:** an app added from the dialog survives a restart; a push shows up as the new `target` within seconds (webhook) or one poll.

### Phase 3 — Diff (out-of-sync detection)

- Parse the target `compose.yaml` (compose-go) and compare with running containers per service: image/tag, env keys, ports, command, missing/extra services, and "build context changed" for `build:` services.
- Produce `SyncPlan`: `changes`, `diff` (git diff of the app folder between `revision` and `target`), `order` (from `depends_on`).
- `outofsync` status in the Applications list, filters and counts.

**Done when:** table-driven tests cover image change, new service, removed service, env change, build change, no change; editing a tag in the repo shows "out of sync" with the right plan in `SyncDialog`.

### Phase 4 — Manual sync

- `POST /api/apps/{id}/sync` with `{pull, prune, dryRun}` (the dialog's checkboxes). Runs `docker compose pull` / `up -d [--build] [--remove-orphans]` at the target commit, one sync at a time per app.
- Sync history → `SyncEntry`; `GET /api/syncs?app=` wired to `ActivityList`.
- Stream sync output to the UI (WebSocket or SSE); invalidate app queries when done.
- Dry run returns the plan without touching Docker.

**Done when:** syncing a test app upgrades its image and records the new revision; a failed `up` is recorded as failed with its output visible.

### Phase 5 — Auto sync + live updates

- Per-app `auto | manual` toggle. Auto apps sync when a new target commit has a non-empty plan.
- Backoff: don't retry the same failing commit in a loop.
- Docker events (filtered by compose label) fanned out over one `GET /api/events` WebSocket; web updates queries from events instead of polling.

**Done when:** a push to an auto app deploys with no clicks; killing a container updates the UI within ~2 s. Tests run with `-race`.

### Phase 6 — Multiple servers (agents)

- Move `internal/node` into a separate `toyoko-agent` binary (same module, `toyoko/toyoko/toyoko-agent`).
- Agent connects out to the server over WebSocket with a per-node join token; reconnects with backoff; server tracks nodes as online/offline.
- Nodes page in the UI (new design needed): list, status, Docker version, CPU/memory, "add node" showing the install command with its token.
- Each app is assigned to a node; sync, status, logs and events are routed through that node's connection. The agent does its own `git pull`.

**Done when:** two machines (or two VMs) each run an agent; apps on both show live status in one dashboard; unplugging one marks it offline without affecting the other.

### Phase 7 — Container tools

- Logs: streamed, follow toggle (replaces `workerLogs` in `ContainerDetails`), stdcopy demux for non-TTY.
- Stats: CPU % / memory sparkline with uPlot (ring buffer outside React).
- Terminal: exec over WebSocket + xterm (fit addon, resize → `ContainerExecResize`), lazy-loaded.
- Restart / stop buttons.

**Done when:** every stream stops on the agent when the drawer closes (test for leaked goroutines); StrictMode doesn't open two sockets.

### Phase 8 — Security and packaging

- Login required for everything; destructive actions, exec and settings especially. Origin/CSRF checks on WebSockets.
- Agent ↔ server traffic over TLS; tokens revocable per node.
- Server embeds `web/dist` (`embed`); Dockerfiles for server and agent; example `compose.yaml` for running Toyoko; README with the Docker-socket warning.
- CI: backend checks + `pnpm lint && pnpm build`.

**Done when:** a fresh VPS can run the server with one compose file and join an agent with one command; CI is green.

---

## Later (not planned yet)

- Watch the image registry for new digests on the same tag (Watchtower-style).
- Paste a compose file in the UI instead of Git.
- Rollback to an earlier commit.
- Notifications (Discord / Slack / email) on sync failure or degraded health.
- Multiple Git repos.

## Out of scope

CI (tests, image builds, registries), Dockerfile-only or source-only deploys, Kubernetes.

## Open questions

1. One repo with a folder per app, or a repo per app?
2. `go-git` or the `git` CLI on the agent?
3. SQLite or a JSON file for the server's storage?
4. Login: one admin password, or rely on a reverse proxy (e.g. Authelia / Cloudflare Access)?
