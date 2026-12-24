# Toyoko

Where's my Jirai gf?

A web UI for Docker on one or more machines: compose apps, containers, logs, terminals, images, volumes, networks and image updates. A server shows the UI, and a small agent on each machine does the work there.

> **Toyoko controls Docker, and whoever controls Docker is root on that machine.** Use a strong password, never open the server to the internet without HTTPS, and only add machines you'd give the server root on.

## Install

You need Docker with the compose plugin on a Linux machine. From a clone of this repository:

```bash
docker compose up -d --build
```

Read the password it made up, then change it under Settings:

```bash
docker compose exec server cat /data/initial-password
```

The UI is at `http://127.0.0.1:8080`, on that machine only. To open it from your own computer, use an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 your-server`), or HTTPS:

### HTTPS

Point a domain at the machine, open ports 80 and 443, and start the included Caddy, which gets a certificate by itself:

```bash
TOYOKO_DOMAIN=toyoko.example.com docker compose --profile https up -d --build
```

Your own reverse proxy works too. It has to pass on the `Host` header and WebSockets, and set `X-Forwarded-Proto` and `X-Forwarded-For`.

## Add another machine

Use **Hosts → Add host** and run the command it shows on the other machine. The agent connects to the server, so that machine needs no open port, but it must be able to reach the server: set up HTTPS first. The command uses the image `ghcr.io/mikaoverdose/toyoko-agent`, which exists once a version is released (below). Until then, build it on the other machine first, from a clone of this repository:

```bash
docker build --target agent -t ghcr.io/mikaoverdose/toyoko-agent:latest .
```

If a machine or its token gets into the wrong hands, **New token** or **Remove** cuts its agent off at once.

## Good to know

- Compose files made in the UI are in `/opt/toyoko/projects` on the machine they run on. Back that folder up, along with the server's `toyoko_data` volume.
- To **adopt** an app that was started outside Toyoko, its agent has to see the app's folder. Mount it at the same path, e.g. `-v /srv/blog:/srv/blog`.
- Don't take down or delete the `toyoko` app from inside Toyoko: that stops the agent halfway. Use `docker compose` for it.
- Lost the password? `docker compose exec server toyoko-server reset-password` makes a new one in `/data/initial-password`.

## Release

Pushing a tag like `v1.0.0` builds both images and publishes them to GitHub's registry. After the first time, make the two packages public in GitHub, or other machines can't pull them.

## Development

See [toyoko/README.md](toyoko/README.md) for the Go side and [docs/plan.md](docs/plan.md) for what comes next.
