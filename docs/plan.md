# Implementation plan

Goal: Toyoko is a **Docker management UI for Compose-based servers**, in the same space as Portainer and Arcane. From one dashboard you see and manage containers, compose projects, images, volumes and networks, first on one machine, then across several VPSes through a small agent.

**GitOps CD comes later** (Part 2): once management is solid, Toyoko can also watch a Git repo, show which projects are out of sync with it, and deploy on request or automatically. Toyoko is never a CI tool: tests and image builds belong in GitHub Actions (or similar).

## Where we are (2026-12-23)

- **Web:** the "sticker desk" UI exists (Applications, Containers, App detail with resource map / list / container drawer, Sync dialog, New app dialog, Repositories, Settings, themes, mascot). Applications, Containers, App detail, Repositories and the container drawer read from the API and refresh from Docker events; the drawer has start / stop / restart / kill / pause / remove. The drawer also has live logs, stats and a terminal. Apps can be created, edited, deployed, taken down, adopted and deleted, with live compose output and a history. Zustand is installed but not used yet.
- **Toyoko server:** `toyoko/toyoko/toyoko-server` serves `/api/health`, `/api/apps`, `/api/apps/{id}`, `/api/containers`, `/api/containers/{id}`, container actions and remove, and WebSockets for events, logs, stats and the terminal from the local Docker. It manages compose projects on disk, runs `docker compose` on them, and records operations in SQLite (Phases 0–4 done). Mutating requests and WebSocket upgrades from another origin, or through a domain name, are refused until login lands.
- **Toyoko agent:** `toyoko/toyoko/toyoko-agent` is a stub until Phase 8.
- **Data model:** `web/src/types/app.types.ts`. An "application" is a compose project (`com.docker.compose.project` label).

---

## What we're building

Feature checklist, based on what Portainer CE and Arcane offer for a single Docker host and for multiple hosts. Kubernetes, Swarm, and Portainer's paid-tier features are not included.

| Area | Features |
| --- | --- |
| Dashboard | Host info (Docker version, OS, CPU / memory / disk), counts of running / stopped / unhealthy containers, disk usage (`system df`), recent events |
| Containers | List all containers (compose and standalone), filter / search; start, stop, restart, kill, pause, remove; logs (follow, search, download); live CPU / memory / network stats; terminal (exec); inspect |
| Compose projects | List projects with health; create from a compose editor (with `.env`); edit and redeploy; up / down / restart / pull; resource map (already built); adopt projects started outside Toyoko |
| Images | List with size and "in use"; pull; remove; prune unused; check for newer versions of the same tag |
| Volumes | List with size and "in use"; create; remove; prune unused |
| Networks | List; create; remove; see which containers are attached |
| Hosts | Several VPSes through `toyoko-agent`, with online / offline status and a host switcher |
| Access | Login; destructive actions and the terminal require it |
| Later | Templates (one-click compose apps), registries with credentials, notifications, users and roles, GitOps CD (Part 2) |

---

## How it works

### Architecture: one server, one agent per VPS

```
                 [ Toyoko server ]   ← web UI + API + database
                  ▲      ▲      ▲
       WebSocket  │      │      │   (agents connect OUT to the server)
                  │      │      │
           [agent]    [agent]    [agent]     one small Go binary per VPS
              │          │          │
        docker.sock docker.sock docker.sock
```

- **Toyoko server** (central): serves the UI and API, stores settings, users, hosts and project files, and forwards actions to the right host.
- **Toyoko agent** (one per VPS): the only part that touches Docker. It runs Docker API calls and `docker compose`, and streams status, events, logs, stats and terminal sessions back.
- Agents connect **outbound** to the server over a WebSocket, so a VPS needs no open inbound ports. If the server goes down, containers keep running.
- **Single-machine mode:** the server talks to the local Docker through the `node` interface. Phases 2–7 are built this way; Phase 8 moves `node` behind the agent, so the split is a move, not a rewrite.

### Compose projects

- A project is a folder with a `compose.yaml` (and optional `.env`) under `projects/` in the server's data directory (`TOYOKO_DATA_DIR`). Toyoko runs `docker compose -p <name>` in that folder. Adopted projects keep their own folder, so relative paths keep working.
- Containers belong to a project through the standard `com.docker.compose.project` label, so projects started by hand still show up. They are **read-only until adopted** (Toyoko needs their compose file to manage them).

### Safety

- The Docker socket is root-equivalent. Until login lands (Phase 7), the server binds to `127.0.0.1` only, and every destructive action asks for confirmation in the UI.

---

## Part 1 — Docker management

### Phase 0 — Backend skeleton ✅

- `internal/api`, `internal/node`, `internal/config`; `http.Server` with timeouts and graceful shutdown; `log/slog`; fake node for tests.

### Phase 1 — Live status on the local machine (read-only) ✅

- `GET /api/apps`, `GET /api/apps/{id}`, `GET /api/containers/{id}`; containers grouped by compose project with health.
- Web: `src/api/` client and `queryOptions()` factories; pages read from the API with loading and error states.

### Phase 2 — Containers page + actions + live updates ✅

- `GET /api/containers`: every container, compose or not, with project, image, state, health, ports, created.
- `POST /api/containers/{id}/{action}` for `start | stop | restart | kill | pause | unpause`; `DELETE /api/containers/{id}` (with `force` and `volumes` options). Actions allowlisted, IDs validated.
- Docker events over one `GET /api/events` WebSocket; the web updates queries from events instead of polling.
- Web: Containers page (new design needed) with filters and search; action buttons in the container drawer and app detail, with a confirm dialog for stop / kill / remove; mutations invalidate the related queries.

**Done when:** stopping a container from the UI flips it to degraded within ~2 s without polling; removing a running container asks first; handler tests cover the allowlist and 404s; tests run with `-race`.

### Phase 3 — Logs, stats and terminal ✅

- Logs: streamed over WebSocket with follow, tail size and timestamps; `stdcopy` demux for non-TTY; search and download in the drawer.
- Stats: CPU %, memory, network I/O sparklines with uPlot (ring buffer outside React).
- Terminal: exec over WebSocket + xterm (fit addon, resize → `ContainerExecResize`), lazy-loaded; shell picker (`sh` / `bash`).
- Replaces the "not available yet" Logs tab and the sample Stats tab.

**Done when:** every stream stops when the drawer closes (test for leaked goroutines); StrictMode doesn't open two sockets; a terminal survives a window resize.

### Phase 4 — Compose projects ✅

- Storage for project files (data directory) and operations (SQLite).
- `POST /api/apps` (name + compose + `.env`), `PUT /api/apps/{id}/compose`, `POST /api/apps/{id}/{up|down|restart|pull}`, `DELETE /api/apps/{id}` (with "also remove volumes" option). Compose file validated (compose-go) before saving.
- Adopt: import the compose file of a project started outside Toyoko (from its `working_dir` label) so it becomes manageable.
- Stream `docker compose` output to the UI; one operation at a time per project.
- Web: `NewAppDialog` becomes a compose editor; "Edit compose" and project action buttons on App detail; Activity list shows recorded operations.

**Done when:** a project created in the UI comes up, survives a server restart, and can be edited and redeployed; a failing `up` shows its output; an adopted project can be redeployed.

### Phase 5 — Images, volumes and networks

- Images: list (size, tags, in use), pull with progress, remove, prune unused.
- Volumes: list (size, driver, in use), create, remove, prune unused.
- Networks: list (driver, attached containers), create, remove.
- Removing something in use is refused with a clear message unless forced.
- Web: three list pages (new design needed); prune shows what will be removed and how much space it frees before confirming.

**Done when:** pulling an image shows progress; prune reports reclaimed space; deleting an in-use volume is refused.

### Phase 6 — Dashboard + image updates

- Dashboard: host info (`docker info`, `system df`), container counts by state, unhealthy list, recent events.
- Image update check: compare the local digest of each image tag with the registry's (on a schedule, default every 6 h); show "update available" on images and projects; one-click "pull and redeploy" for a project.

**Done when:** a project using an outdated `:latest` image shows "update available", and updating redeploys it.

### Phase 7 — Login and packaging

- Login required for everything (open question 3); session cookie, CSRF protection, `Origin` checks on every WebSocket.
- Server embeds `web/dist` (`embed`); Dockerfile and an example `compose.yaml` for running Toyoko; README with the Docker-socket warning.
- CI: Go checks + `pnpm lint && pnpm build`.

**Done when:** a fresh VPS can run Toyoko from one compose file, and nothing works without logging in; CI is green.

### Phase 8 — Multiple hosts (agents)

- Move `internal/node` into `toyoko-agent` (same module, `toyoko/toyoko/toyoko-agent`); new layout: each binary gets its own `internal/`, shared message types in `internal/protocol`.
- Agent connects out over WebSocket (TLS) with a per-host join token; reconnects with backoff; tokens revocable; server tracks hosts as online / offline.
- Hosts page (new design needed): list, status, Docker version, CPU / memory, "add host" showing the install command with its token; host switcher in the header.
- Every API call, stream and project is scoped to a host.

**Done when:** two machines (or VMs) each run an agent and show up in one dashboard; unplugging one marks it offline without affecting the other.

---

## Part 2 — GitOps CD (later)

Built on top of compose projects: a project can get a **Git source** instead of a compose file edited in the UI.

```
git push
  → GitHub webhook to the server (instant), or a slow poll as backup
  → server fetches the repo, reads the new commit
  → for each Git project: desired (compose.yaml at target commit) vs actual
  → different? → "out of sync" in the UI
  → sync (button, or automatic): agent checks out the commit → docker compose pull / build → up -d
```

- Supported: **prebuilt images** (`image: myorg/api:1.9.0`; deploy = `pull` + `up -d`) and **build on the server** (`build: .`; deploy = `up -d --build`). Not supported: Dockerfile-only repos, buildpacks, central image builds.

### Phase 9 — Git source

- Settings: repo URL, branch, credentials (deploy key or token, server-side only).
- Fetch on webhook (`POST /api/webhooks/git`, signature checked) and on a slow poll (default 5 min).
- A project can point at `<repo>/<path>/compose.yaml`; `GET /api/repositories` wired to `RepositoriesPage`.
- `revision` = commit last deployed, `target` = repo HEAD.

**Done when:** a push shows up as the new `target` within seconds (webhook) or one poll.

### Phase 10 — Diff (out-of-sync detection)

- Compare the target `compose.yaml` with running containers per service: image / tag, env keys, ports, command, missing / extra services, build context changed.
- Produce `SyncPlan`: `changes`, `diff` (git diff between `revision` and `target`), `order` (from `depends_on`); `outofsync` status in lists, filters and counts.

**Done when:** table-driven tests cover image change, new service, removed service, env change, build change, no change.

### Phase 11 — Sync (manual and auto)

- `POST /api/apps/{id}/sync` with `{pull, prune, dryRun}` (the Sync dialog's checkboxes); sync history → `SyncEntry`.
- Per-project `auto | manual`; auto projects sync when a new target has a non-empty plan; backoff so a failing commit isn't retried in a loop.

**Done when:** a push to an auto project deploys with no clicks; a failed sync is recorded with its output.

---

## Later (not planned yet)

- Templates: one-click compose apps from a template list.
- Registries with credentials (private image pulls).
- Notifications (Discord / Slack / email) on unhealthy containers, failed deploys, or available updates.
- Users and roles; audit log of actions.
- Volume file browser; container file browser.
- Rollback to an earlier commit (Part 2).

## Out of scope

CI (tests, image builds), Kubernetes, Docker Swarm.

## Open questions

1. Should the Applications page stay the home page, or should a Dashboard (Phase 6) replace it?
2. ~~SQLite or a JSON file for settings, users and hosts?~~ SQLite (`internal/store`). Project files live on disk.
3. Login: one admin password, or rely on a reverse proxy (e.g. Authelia / Cloudflare Access)?
4. Show standalone containers (no compose project) under Applications too, or only on the Containers page?
5. Part 2: one repo with a folder per project, or a repo per project? `go-git` or the `git` CLI?

## Sources

Feature list based on:

- [Arcane on GitHub](https://github.com/getarcaneapp/arcane)
- [Why Arcane might be the next big Docker UI for the home lab](https://www.virtualizationhowto.com/2025/12/why-arcane-might-be-the-next-big-docker-ui-for-the-home-lab/)
- [Portainer CE on Docker Hub](https://hub.docker.com/r/portainer/portainer-ce)
- [Portainer on GitHub](https://github.com/portainer/portainer)
