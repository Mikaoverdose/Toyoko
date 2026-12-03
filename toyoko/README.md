# toyoko

One Go module, two binaries:

- **`toyoko/toyoko-server`**: the central Toyoko server. Serves the web UI's `/api`, stores apps, nodes and sync history, receives Git webhooks, and decides what is out of sync. In single-machine mode it talks to the local Docker directly.
- **`toyoko/toyoko-agent`**: runs on each VPS and is the only part that touches Docker. It connects out to the server over a WebSocket, pulls the Git repo, runs `docker compose`, and streams status, events, logs and stats back. **Stub until Phase 6.**

Shared code lives in `internal/` (`node` is the Docker side that moves behind the agent in Phase 6). Tests live in `test/unit` and `test/integration`.

```bash
go run ./toyoko/toyoko-server           # listens on 127.0.0.1:8080 (TOYOKO_ADDR to change)
gofmt -l . && go vet ./... && go test ./...
```
