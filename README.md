# Toyoko

Where's my Jirai gf?

A web UI for Docker on one or more machines: compose apps, containers, logs, terminals, images, volumes, networks and image updates. A server shows the UI, and a small agent on each machine does the work there.

> **Toyoko controls Docker, and whoever controls Docker is root on that machine.** Use a strong password, never open the server to the internet without HTTPS, and only add machines you'd give the server root on.

## Install

You need Docker with the compose plugin on a Linux machine, and the two files in [`deploy/`](deploy), not the code:

```bash
mkdir toyoko && cd toyoko
curl -fsSLO https://raw.githubusercontent.com/Mikaoverdose/Toyoko/main/deploy/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/Mikaoverdose/Toyoko/main/deploy/.env.example
docker compose up -d
```

The UI is at `http://127.0.0.1:8080`, on that machine only. Log in as `admin` with the password `admin`, and **change the password under Settings right away**, before you turn on HTTPS: everyone knows the default.

To open the UI from your own computer, use an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 your-server`), or HTTPS:

### Private network, without HTTPS

If all your machines share your provider's private network (a VPC), set `TOYOKO_ADDRESS` in `.env` to the private address of this machine, like `10.0.0.2`, and run `docker compose up -d`. Never use its public address: this is plain HTTP.

Open the UI through a tunnel to that address: `ssh -L 8080:10.0.0.2:8080 your-server`, then `http://localhost:8080`. When you add a machine, replace `localhost` in the command it shows with the private address.

### HTTPS

Either way, you need a domain that points to this machine.

**With your own certificate.** Next to `compose.yaml`, make a folder `certs` with `cert.pem` (the full chain) and `key.pem`. The server runs as user 1000 and has to be able to read both:

```bash
curl -fsSLO https://raw.githubusercontent.com/Mikaoverdose/Toyoko/main/deploy/compose.https.yaml
sudo chown -R 1000 certs && sudo chmod 400 certs/key.pem
```

Remove the `#` before `COMPOSE_FILE` in `.env` and run `docker compose up -d`. The UI is then at `https://your-domain`, open to every network this machine is on. When you renew the certificate, replace the two files; no restart needed. It has to be one that other machines trust, such as Let's Encrypt: agents refuse a self-signed one.

**With a reverse proxy.** Put your own (Nginx, Caddy, Traefik, a tunnel) in front of `127.0.0.1:8080`. It has to pass on the `Host` header and WebSockets, and set `X-Forwarded-Proto` and `X-Forwarded-For`. If the proxy is a container, add it to the `toyoko_default` network and use `server:8080`.

If port 8080 is taken, change `TOYOKO_PORT` in `.env`.

## Add another machine

Use **Hosts → Add host** and run the command it shows on the other machine. The agent connects to the server, so that machine needs no open port, but it must be able to reach the server: set up HTTPS or a private network first. That is all the other machine needs: the command downloads the agent's image.

If a machine or its token gets into the wrong hands, **New token** or **Remove** cuts its agent off at once.

## Update

**Hosts** shows when there is a newer Toyoko, and **Check for updates** looks right away. Press **Update Toyoko** on every host, the main machine last: an agent that is too old for a new server can't connect, and then has to be updated by hand. Your apps keep running. If a new agent on another machine doesn't start, the old one comes back.

The main machine needs its `compose.yaml` and `.env` still in the folder you started it from.

### By hand

Agents from before this button existed (v0.1.2 and older) have to be updated by hand once. On the main machine, in the folder with `compose.yaml`:

```bash
docker compose pull && docker compose up -d
```

On the others, download the new agent, remove the old one, and run its install command again. The token in that command is shown only once, so keep the command somewhere safe or make a **New token**.

```bash
docker pull ghcr.io/mikaoverdose/toyoko-agent:latest && docker rm -f toyoko-agent
```

## Good to know

- Compose files made in the UI are in `/opt/toyoko/projects` on the machine they run on. Back that folder up, along with the server's `toyoko_data` volume.
- To **adopt** an app that was started outside Toyoko, its agent has to see the app's folder. Mount it at the same path, e.g. `-v /srv/blog:/srv/blog`.
- Toyoko can stop, kill and delete containers, and asks first each time. It has no buttons to delete apps, networks or named volumes, and it deletes only images that no container uses. For anything else use the `docker` command on the machine.
- Don't restart, deploy, stop or delete the `toyoko` app or its containers from its pages for apps and containers: that stops the agent halfway, or for good. Use **Update Toyoko** or `docker compose`.
- Lost the username or password? `docker compose exec server toyoko-server reset-password` makes a new one in `/data/initial-password`, for the username `admin`.

## Release

Pushing a tag like `v1.0.0` builds both images and publishes them to GitHub's registry. The install steps above need at least one release. If a machine isn't allowed to download the images, make both packages public in their settings on GitHub.

To run the code as it is, without a release, build both images in a clone first:

```bash
docker build --target server -t ghcr.io/mikaoverdose/toyoko-server:latest .
docker build --target agent -t ghcr.io/mikaoverdose/toyoko-agent:latest .
cd deploy && docker compose up -d
```

## Development

See [toyoko/README.md](toyoko/README.md) for the Go side and [docs/plan.md](docs/plan.md) for what comes next.

A pre-commit hook formats staged `web/` files with Biome. It needs [bun](https://bun.sh) and the installed `web/` dependencies. Enable it once per clone:

```bash
git config core.hooksPath .githooks
```
