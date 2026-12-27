# toyoko

One Go module, two binaries:

- **`toyoko/toyoko-server`**: serves the web UI, handles login and hosts, and passes every other request on to the right agent. It never touches Docker.
- **`toyoko/toyoko-agent`**: runs on each machine and is the only part that touches Docker. It connects out to the server over one WebSocket and answers the requests that come through it: Docker API calls, `docker compose`, events, logs, stats and terminals. It needs the `docker` command with the compose plugin.

Their code is in `internal/server` and `internal/agent`, which must not import each other (`../test/separation_test.go` checks that). The rest of `internal/` is shared: `protocol` (their connection), `sqlite` and `datadir`. All tests are in `../test`, a Go module of their own named `toyoko/test`: Go only lets import paths under `toyoko/` use `internal/`. After changing dependencies here, run `go mod tidy` there too. Keep `-count=1`: Go's test cache does not see `separation_test.go` reading files outside its module, so it could repeat an old pass.

```bash
go run ./toyoko/toyoko-server   # in one terminal
go run ./toyoko/toyoko-agent    # in another
pnpm --dir ../web dev           # the UI, at http://localhost:5173
```

The agent finds the server on the same machine by itself. The first password is in `initial-password` in the data directory.

```bash
gofmt -l . ../test && go vet ./...
cd ../test
go vet ./... && go test -race -count=1 ./...
go test -tags integration ./agent/integration  # needs Docker and the redis:alpine image
```

## Settings

Both read environment variables.

| Variable | Used by | Default | |
| --- | --- | --- | --- |
| `TOYOKO_DATA_DIR` | both | `toyoko` in the user's config directory | Databases, and the agent's compose projects |
| `TOYOKO_ADDR` | server | `127.0.0.1:8080` | Where to listen, over plain HTTP |
| `TOYOKO_TLS_CERT`, `TOYOKO_TLS_KEY` | server | | Certificate and key files (PEM). With both set, it serves HTTPS too |
| `TOYOKO_TLS_ADDR` | server | `:8443` | Where to listen for HTTPS |
| `TOYOKO_LOCAL_TOKEN_FILE` | server | `local-agent-token` in the data directory | Where to leave the token for the agent on this machine |
| `TOYOKO_AGENT_IMAGE` | server | `ghcr.io/mikaoverdose/toyoko-agent:latest` | Image in the "Add host" command |
| `TOYOKO_SERVER` | agent | `http://127.0.0.1:8080` | The server's address |
| `TOYOKO_ALLOW_HTTP` | agent | `false` | Allow `http://` to another machine. Only for a private network |
| `TOYOKO_TOKEN` | agent | | This host's token |
| `TOYOKO_TOKEN_FILE` | agent | `local-agent-token` in the data directory | Read when `TOYOKO_TOKEN` is not set |
| `TOYOKO_UPDATE_INTERVAL` | agent | `6h` | How often to look for newer images, `0` for never |
