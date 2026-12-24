# toyoko

One Go module, two binaries:

- **`toyoko/toyoko-server`**: serves the web UI, handles login and hosts, and passes every other request on to the right agent. It never touches Docker.
- **`toyoko/toyoko-agent`**: runs on each machine and is the only part that touches Docker. It connects out to the server over one WebSocket and answers the requests that come through it: Docker API calls, `docker compose`, events, logs, stats and terminals. It needs the `docker` command with the compose plugin.

Each has its own `internal/` folder, so neither can import the other's code. What they share is in the `internal/` next to this file: `protocol` (their connection), `sqlite` and `datadir`. Tests are in `test/` folders beside the code they test.

```bash
go run ./toyoko/toyoko-server   # in one terminal
go run ./toyoko/toyoko-agent    # in another
pnpm --dir ../web dev           # the UI, at http://localhost:5173
```

The agent finds the server on the same machine by itself. The first password is in `initial-password` in the data directory.

```bash
gofmt -l . && go vet ./... && go test -race ./...
go test -tags integration ./toyoko/toyoko-agent/test/integration  # needs Docker and the redis:alpine image
```

## Settings

Both read environment variables.

| Variable | Used by | Default | |
| --- | --- | --- | --- |
| `TOYOKO_DATA_DIR` | both | `toyoko` in the user's config directory | Databases, and the agent's compose projects |
| `TOYOKO_ADDR` | server | `127.0.0.1:8080` | Where to listen, over plain HTTP |
| `TOYOKO_LOCAL_TOKEN_FILE` | server | `local-agent-token` in the data directory | Where to leave the token for the agent on this machine |
| `TOYOKO_AGENT_IMAGE` | server | `ghcr.io/mikaoverdose/toyoko-agent:latest` | Image in the "Add host" command |
| `TOYOKO_SERVER` | agent | `http://127.0.0.1:8080` | The server's address |
| `TOYOKO_ALLOW_HTTP` | agent | `false` | Allow `http://` to another machine. Only for a private network |
| `TOYOKO_TOKEN` | agent | | This host's token |
| `TOYOKO_TOKEN_FILE` | agent | `local-agent-token` in the data directory | Read when `TOYOKO_TOKEN` is not set |
| `TOYOKO_UPDATE_INTERVAL` | agent | `6h` | How often to look for newer images, `0` for never |
