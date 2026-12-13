---
name: digitalocean-droplet-deploy
description: How to deploy the calendy.io Go backend to a DigitalOcean Droplet (build static binary or Docker image, systemd or docker run, env file, reverse proxy with TLS, health check, rollback). Use when asked to deploy, provision a Droplet, set up doctl, write a systemd unit or Caddy/nginx config, update secrets on the server, or roll back a release.
---

# Deploying the backend to a DigitalOcean Droplet

Written for this repo: one Go binary (`main.go`), configured only by env vars
(`config/config.go`), listening on `PORT`. The `Dockerfile` builds it with
`CGO_ENABLED=0` and exposes 8080. The database and auth are Supabase (external),
email is Cloudflare, so the Droplet runs only the API.

Never put secrets in the repo, in shell history, or in a unit file. Do not run
any command that creates billable resources (`doctl compute droplet create`) or
touches the production server without the user confirming first.

## 1. One-time setup

- `doctl auth init`, then create the Droplet (Ubuntu LTS, add your SSH key,
  enable the DO firewall: allow 22 from your IP, 80 and 443 from anywhere;
  do NOT open 8080).
- On the server: create a non-root user `calendy`, `/opt/calendy/` owned by it,
  and `/etc/calendy/env` (mode `600`, owner root) holding every variable from
  `.env.template`. Required ones fail startup if empty: `PORT`, `DATABASE_URL`,
  `ACCESS_CONTROL_ALLOW_ORIGIN`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`,
  `FRONTEND_URL`, `AUTH_STATE_KEY`.
- Production values that differ from local: `COOKIE_SECURE=true`,
  `ACCESS_CONTROL_ALLOW_ORIGIN` = the real frontend origin,
  `CLIENT_IP_HEADER` matching the proxy in front (`CF-Connecting-IP` only if
  traffic really comes through Cloudflare, otherwise `X-Forwarded-For`, or the
  rate limiter will see the wrong IP).
- `DATABASE_URL`: use the Supabase pooler string suited to a long-lived server.

## 2. Build and ship (no Docker)

```sh
make check
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o calendy-api .
REL=$(date +%Y%m%d%H%M%S)
ssh calendy@HOST "mkdir -p /opt/calendy/releases/$REL"
scp calendy-api calendy@HOST:/opt/calendy/releases/$REL/app
ssh calendy@HOST "ln -sfn /opt/calendy/releases/$REL /opt/calendy/current && sudo systemctl restart calendy"
```

Check the Droplet CPU arch (`uname -m`) and match `GOARCH`. Keep the last 3-5
releases; rollback is re-pointing `current` and restarting.

## 3. systemd unit `/etc/systemd/system/calendy.service`

```ini
[Unit]
Description=calendy API
After=network-online.target
Wants=network-online.target

[Service]
User=calendy
WorkingDirectory=/opt/calendy/current
EnvironmentFile=/etc/calendy/env
ExecStart=/opt/calendy/current/app
Restart=always
RestartSec=2
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

`sudo systemctl daemon-reload && sudo systemctl enable --now calendy`.
Logs: `journalctl -u calendy -f`.

## 4. TLS reverse proxy (Caddy, simplest)

`/etc/caddy/Caddyfile`:

```
api.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Set `PORT=8080` in the env file and bind nothing else publicly. Caddy gets and
renews certificates itself; DNS A record must point at the Droplet first.

## 5. Docker alternative

Use the repo `Dockerfile`: build on the Droplet or push to a registry, then
`docker run -d --name calendy --restart unless-stopped --env-file /etc/calendy/env -p 127.0.0.1:8080:8080 IMAGE`.
Keep the previous image tag so rollback is a re-run with the old tag.

## 6. Verify and roll back

- `systemctl is-active calendy`, `curl -fsS https://api.example.com/health`
  (`GET /health` in `main.go`), and
  one authenticated call such as `GET /api/auth/session`.
- Rollback: `ln -sfn /opt/calendy/releases/<previous> /opt/calendy/current && sudo systemctl restart calendy`.
- Changing a secret: edit `/etc/calendy/env`, then `systemctl restart calendy`.
  SQL schema changes in `sql/schema/` are applied to Supabase separately and
  must be backward compatible with the release still running.

## Gotchas

- Startup exits immediately if a required env var is empty: read
  `journalctl -u calendy -n 50` first.
- Behind Caddy the client IP comes from a header; see `CLIENT_IP_HEADER` above.
- OAuth redirect URLs (`GOOGLE_CALENDAR_REDIRECT_URL`,
  `OUTLOOK_CALENDAR_REDIRECT_URL`) and Supabase's allowed URLs must be updated
  to the production domain.
