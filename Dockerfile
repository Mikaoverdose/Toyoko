# Two images: --target server and --target agent.

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
RUN npm install --global pnpm@10.32.0
WORKDIR /src
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
WORKDIR /src
COPY toyoko/go.mod toyoko/go.sum ./
RUN go mod download
COPY toyoko/ ./
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH

FROM go AS build-server
COPY --from=web /src/dist/ toyoko/toyoko-server/internal/web/dist/
RUN go build -trimpath -ldflags="-s -w" -o /out/toyoko-server ./toyoko/toyoko-server

FROM go AS build-agent
RUN go build -trimpath -ldflags="-s -w" -o /out/toyoko-agent ./toyoko/toyoko-agent

FROM alpine:3.23 AS server
# /token is where the agent on the same machine finds its token.
RUN adduser -D -H -u 1000 toyoko && install -d -m 0700 -o toyoko -g toyoko /data /token
COPY --from=build-server /out/toyoko-server /usr/local/bin/
USER toyoko
ENV TOYOKO_ADDR=:8080 TOYOKO_DATA_DIR=/data TOYOKO_LOCAL_TOKEN_FILE=/token/local-agent-token
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD wget -qO /dev/null http://127.0.0.1:8080/api/health
ENTRYPOINT ["toyoko-server"]

# The base brings the docker command with compose, which deploys need.
FROM docker:28-cli AS agent
COPY --from=build-agent /out/toyoko-agent /usr/local/bin/
# Mount the same path from the host: Docker resolves the ./folders in a
# compose file on the host, not in this container.
ENV TOYOKO_DATA_DIR=/opt/toyoko
ENTRYPOINT ["toyoko-agent"]
