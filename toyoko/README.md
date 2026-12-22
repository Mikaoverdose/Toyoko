# toyoko

One Go module, two binaries:

- **`toyoko/toyoko-server`**: the central Toyoko server. Serves the web UI's `/api`, stores apps, nodes and sync history, receives Git webhooks, and decides what is out of sync. In single-machine mode it talks to the local Docker directly.
- **`toyoko/toyoko-agent`**: runs on each VPS and is the only part that touches Docker. It connects out to the server over a WebSocket, runs Docker API calls and `docker compose`, and streams status, events, logs and stats back. **Stub until Phase 8.**

The server keeps its SQLite database and the compose projects made in the UI in `TOYOKO_DATA_DIR` (default: `toyoko` in the user's config directory, e.g. `~/.config/toyoko`). It needs the `docker` command with the compose plugin.

Shared code lives in `internal/` (`node` is the Docker side that moves behind the agent in Phase 8). Tests live in `test/unit` and `test/integration`.

```bash
go run ./toyoko/toyoko-server           # listens on 127.0.0.1:8080 (TOYOKO_ADDR to change)
gofmt -l . && go vet ./... && go test ./...
go test -tags integration ./test/integration  # needs Docker and the redis:alpine image
```
