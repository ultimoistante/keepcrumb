![image info](./images/logo_big.svg)

A privacy-focused, multi-user note-taking app with a **Go** backend, a **SvelteKit + Tailwind** web frontend, and a **Capacitor + Svelte** mobile app for Android and iOS.

---

## Features

- **Rich text editor** — TipTap-powered editor with a toolbar (headings, bold/italic/strikethrough, links, bullet/ordered/task lists, tables, code blocks, blockquotes, emoji picker, undo/redo) and a table context toolbar
- **Secret notes** — body encrypted at rest with **AES-256-GCM** using a per-user random data key, itself encrypted with a key derived from your **vault password** via **Argon2id** and a server-side pepper (`VAULT_PEPPER`). After 5 wrong attempts the vault locks with exponential back-off. Encryption is **server-side**: the server sees the plaintext while unlocking. Attachments of secret notes are **not** encrypted.
- **File attachments** — attach any file to a note; images are shown as clickable thumbnails with a full-size lightbox and download button; audio files are played back inline with an HTML5 player
- **Voice memos** — record audio directly from the note editor; saved as an attachment
- **Note references** — insert links to other notes via the bottom bar picker
- **Multi-user** — single SQLite database with per-user data isolation
- **Admin user management** — admin users can create, edit and delete accounts from the admin page (useful when self-registration is disabled)
- **Auth** — JWT access tokens (15 min) + httpOnly refresh tokens (7 days), auto-rotated; mobile client uses refresh token stored in the platform keystore (iOS Keychain / Android Keystore) instead of httpOnly cookie
- **Pinning, search, color labels, tags**
- **Note cards** — show last-modified timestamp, attachment count badge, secret/pinned badges
- **Light / dark theme** with system preference detection, and three colour palettes (Crumb, Zinc, Teal) chosen in Settings
- **Responsive web interface** built with shadcn-svelte components; works on desktop and phone browsers
- **Mobile app** — full feature parity native Android/iOS app built with Capacitor; runtime-configurable server URL; bottom-tab navigation; touch-optimised UI (bottom-sheet modals, scrollable editor toolbar, long-press detection)

---

## Contents

- [Project structure](#project-structure)
- [Running in development](#running-in-development)
- [Installation on a server (Debian / Alpine)](#installation-on-a-server-debian--alpine)
- [Server administration](#server-administration)
- [Manual build and run](#manual-build-and-run)
- [Mobile client (Android / iOS)](#mobile-client-android--ios)
- [Environment variables (backend)](#environment-variables-backend)
- [Backups and secrets](#backups-and-secrets)
- [Troubleshooting](#troubleshooting)
- [API overview](#api-overview)

---

## Project structure

```
keepcrumb/
├── backend/                 Go API (chi router, SQLite/sqlx, bcrypt, Argon2id, AES-GCM)
│   ├── config/              Environment config
│   ├── database/            SQLite connection, schema migrations, maintenance
│   ├── models/              User, Note & Attachment structs
│   ├── handlers/            HTTP handlers (setup, auth, notes, attachments, tags, admin)
│   ├── middleware/          JWT auth and trusted-proxy client IP
│   ├── server/              Router, security headers, static web frontend
│   ├── vault/               Secret-note key management
│   ├── utils/               Crypto helpers (AES-GCM, Argon2id, bcrypt, JWT)
│   ├── internal/testenv/    Test server used by the integration tests
│   └── main.go              Entry point
├── frontend/                SvelteKit web app, built as a static single-page app
│   └── src/
│       ├── routes/          Pages: / (home), /login, /register, /settings, /admin, /setup
│       └── lib/             API client, stores, components
├── mobile/                  Capacitor + Svelte mobile app (Android / iOS)
│   └── src/
│       ├── App.svelte       Root shell: init flow, routing, bottom tab bar
│       ├── routes/          Screens
│       └── lib/             API client, server URL settings, stores, components
├── deploy/                  Server installation (Debian / systemd, Alpine / OpenRC)
└── scripts/                 Development helpers
```

---

## Running in development

### Prerequisites

| Tool | Version | Notes |
|------|---------|-------|
| Go | ≥ 1.21 | the version in `backend/go.mod` is downloaded automatically if yours is older |
| GCC and libc headers | any recent | needed by `go-sqlite3` (CGO) |
| Node.js and npm | ≥ 18 | |
| openssl, curl | any | used by the development scripts |

### First run

```bash
git clone <repository> keepcrumb
cd keepcrumb
(cd frontend && npm install)
./run.sh
```

`run.sh` builds the backend and starts it on `:8080`, then starts the SvelteKit dev server on `:5173`.

1. Open **http://localhost:5173**. On an empty database you are taken to the first-time setup page.
2. Paste the **setup token** printed by `run.sh` (also in `/tmp/keepcrumb-backend.log`).
3. Create the administrator account.
4. To use secret notes, set a vault password in **Settings**.

On the first run, `JWT_SECRET` and `VAULT_PEPPER` are generated into `backend/.dev-secrets` (git-ignored). Keep that file as long as you keep the development database: without the same `VAULT_PEPPER` its secret notes cannot be read. Never use it in production.

### Scripts

| Script | Description |
|--------|-------------|
| `./run.sh` | Build and start both development servers |
| `./stop.sh` | Stop both servers |
| `./restart.sh` | Stop, then start again |
| `./reset.sh` | **Delete the development database**, rebuild and restart the backend |

Logs: `/tmp/keepcrumb-backend.log` and `/tmp/keepcrumb-frontend.log`.

### Separate terminals

```bash
# Terminal 1 – backend
. scripts/dev-env.sh
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o keepcrumb-backend . && ./keepcrumb-backend

# Terminal 2 – frontend (proxies /api to localhost:8080)
cd frontend && npm run dev
```

### Tests

```bash
cd backend  && CGO_CFLAGS="-Wno-discarded-qualifiers" go test ./...
cd frontend && npm test
cd mobile   && npm test
```

---

## Installation on a server (Debian / Alpine)

In production **one service** serves both the API and the web frontend. HTTPS is terminated by a reverse proxy. Debian uses systemd; Alpine uses OpenRC.

```
browser / mobile app ──HTTPS──▶ reverse proxy ──HTTP──▶ keepcrumb (127.0.0.1:8080)
```

### 1. Requirements

- A Debian or Alpine system and root access.
- Network access during installation: distribution packages, Go modules, npm packages and, if the distribution's Go is older than 1.21, a Go toolchain from `dl.google.com`. If it is between 1.21 and the version in `go.mod`, Go downloads the required toolchain itself.
- Node.js ≥ 18 from the distribution (installed by the script).
- Enough memory and disk to compile Go and the web frontend. If the build is killed on a small machine, add swap.
- A domain name and a reverse proxy with a TLS certificate.

### 2. Get the code

Debian (as root):

```bash
apt-get update && apt-get install -y git
git clone <repository> /usr/local/src/keepcrumb
cd /usr/local/src/keepcrumb
```

Alpine (as root):

```sh
apk add --no-cache git
git clone <repository> /usr/local/src/keepcrumb
cd /usr/local/src/keepcrumb
```

### 3. Run the installer

```sh
./deploy/install.sh --url https://notes.example.com
```

(prefix with `sudo` if you are not root). `--url` is the public address typed in the browser. It is used only on the first installation; later, edit `FRONTEND_URL` in the configuration file.

The installer:

1. installs the build dependencies;
2. compiles backend and frontend in a temporary directory under `/var/tmp`;
3. creates the unprivileged system user `keepcrumb`;
4. writes `/etc/keepcrumb/keepcrumb.env`, generating `JWT_SECRET` and `VAULT_PEPPER`;
5. installs the program, the `keepcrumbctl` command and the service (on Alpine also a logrotate rule, and enables `crond`);
6. enables the service at boot, starts it, waits for it to answer and prints the setup token.

| Path | Content |
|------|---------|
| `/opt/keepcrumb/bin/keepcrumb` | server program |
| `/opt/keepcrumb/web/` | web frontend |
| `/etc/keepcrumb/keepcrumb.env` | configuration and secrets (`root:keepcrumb`, mode 640) |
| `/var/lib/keepcrumb/` | database and attachments |
| `/var/backups/keepcrumb/` | database and configuration copies taken before each upgrade |
| `/var/log/keepcrumb/keepcrumb.log` | log on Alpine (Debian logs to the journal) |
| `/etc/systemd/system/keepcrumb.service` | Debian service |
| `/etc/init.d/keepcrumb` | Alpine service |
| `/usr/local/sbin/keepcrumbctl` | management command |

### 4. Save the secrets

```sh
grep -E '^(JWT_SECRET|VAULT_PEPPER)=' /etc/keepcrumb/keepcrumb.env
```

> ⚠️ Store `VAULT_PEPPER` in a password manager, outside the server. **If it is lost or changed, every secret note becomes permanently unreadable.** Changing `JWT_SECRET` only invalidates the current access tokens, which clients renew.

### 5. Check that the service answers

```sh
keepcrumbctl status
curl http://127.0.0.1:8080/api/health      # {"status":"ok"}
```

### 6. Configure the reverse proxy

The service listens only on `127.0.0.1:8080`. The proxy must accept request bodies slightly larger than `MAX_UPLOAD_MB`.

**nginx**

```nginx
server {
    listen 80;
    server_name notes.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    server_name notes.example.com;

    ssl_certificate     /etc/letsencrypt/live/notes.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/notes.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host              $host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        client_max_body_size 51m;
        proxy_read_timeout   300s;
        proxy_send_timeout   300s;
    }
}
```

The certificate paths are those used by certbot; adapt them to your setup.

**Caddy** (obtains the certificate itself):

```
notes.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

**Proxy on another machine:** in `/etc/keepcrumb/keepcrumb.env` set `LISTEN_ADDR` to the server's LAN address and `TRUSTED_PROXIES` to the proxy's address, run `keepcrumbctl restart`, and use a firewall so that only the proxy can reach port 8080. `keepcrumbctl` and the installer use the same `LISTEN_ADDR` for their health check.

### 7. First-time setup

1. Open `https://notes.example.com`.
2. Get the token on the server: `keepcrumbctl token`.
3. Paste it, create the administrator account and choose whether others may register themselves.
4. In **Settings**, set a vault password to use secret notes.
5. Add further users from the **Users** page.

The generated token changes at every restart until setup is completed. To fix it in advance, add `SETUP_TOKEN=...` to the configuration file.

### Trying it without a reverse proxy

From your computer, open an SSH tunnel and browse to `http://localhost:8080` (Chrome and Firefox accept secure cookies on `localhost`):

```bash
ssh -L 8080:127.0.0.1:8080 user@server
```

### Plain HTTP on a LAN (not recommended)

Login and vault passwords would travel unencrypted. If you accept that, set in the configuration file:

```
LISTEN_ADDR=0.0.0.0
COOKIE_SECURE=false
FRONTEND_URL=http://192.168.1.10:8080
```

then `keepcrumbctl restart`. Release builds of the mobile app refuse plain HTTP servers, and browsers disable voice recording on insecure pages.

---

## Server administration

### Service commands

| Command | Action |
|---------|--------|
| `keepcrumbctl start` / `stop` / `restart` | control the service |
| `keepcrumbctl status` | show its state |
| `keepcrumbctl enable` / `disable` | start at boot, or not |
| `keepcrumbctl logs` | last 100 log lines |
| `keepcrumbctl logs -f` | follow the log |
| `keepcrumbctl token` | show the first-run setup token |

The native tools work too: `systemctl ... keepcrumb` and `journalctl -u keepcrumb` on Debian, `rc-service keepcrumb ...` on Alpine.

### Changing the configuration

Edit `/etc/keepcrumb/keepcrumb.env` (plain `KEY=value` lines, no spaces around `=`), then `keepcrumbctl restart`.

To keep the data elsewhere, change `DB_PATH` and `ATTACHMENTS_DIR` and make the directory writable by `keepcrumb`. On Debian the service is sandboxed, so also allow the directory with `systemctl edit keepcrumb`:

```ini
[Service]
ReadWritePaths=/srv/keepcrumb
```

On Alpine the service always starts in `/var/lib/keepcrumb`; absolute paths elsewhere only need the right ownership.

### Upgrading

```sh
cd /usr/local/src/keepcrumb
git pull
./deploy/install.sh
```

The installer builds first, then stops the service, copies the database and configuration to `/var/backups/keepcrumb/<date>/`, installs and restarts. Configuration, secrets and data are kept. **Attachments are not copied**: back them up yourself.

Database migrations are one-way. To go back to an older version, restore the database copy made before the upgrade (see [Restore](#restore)) and install the old version.

### Moving existing data to the server

Install first, then:

```sh
keepcrumbctl stop
cp keepcrumb.db /var/lib/keepcrumb/keepcrumb.db          # copy the -wal and -shm files too, if present
rm -rf /var/lib/keepcrumb/attachments
cp -R attachments /var/lib/keepcrumb/attachments
chown -R keepcrumb:keepcrumb /var/lib/keepcrumb
```

Before starting, set in the configuration file the **same `VAULT_PEPPER`** used with that database (for a development database: the one in `backend/.dev-secrets`). Databases from versions without a pepper accept the new one; their users upgrade the vault once in Settings.

```sh
keepcrumbctl start
```

Database and attachments must come from the same moment: at startup the server deletes attachment files that the database does not know.

### Uninstalling

Debian:

```sh
systemctl disable --now keepcrumb
rm /etc/systemd/system/keepcrumb.service
systemctl daemon-reload
rm -rf /opt/keepcrumb /usr/local/sbin/keepcrumbctl
userdel keepcrumb
```

Alpine:

```sh
rc-service keepcrumb stop
rc-update del keepcrumb default
rm /etc/init.d/keepcrumb /etc/logrotate.d/keepcrumb
rm -rf /opt/keepcrumb /usr/local/sbin/keepcrumbctl
deluser keepcrumb
```

These commands keep your data. To erase it as well, **irreversibly**, delete `/var/lib/keepcrumb`, `/etc/keepcrumb`, `/var/backups/keepcrumb` and `/var/log/keepcrumb`.

---

## Manual build and run

For other distributions, or to see what the installer does:

```bash
(cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -trimpath -o keepcrumb .)
(cd frontend && npm ci && npm run build)       # static site in frontend/build

JWT_SECRET="..." VAULT_PEPPER="..." \
WEB_DIR="$PWD/frontend/build" \
DB_PATH="$PWD/data/keepcrumb.db" ATTACHMENTS_DIR="$PWD/data/attachments" \
FRONTEND_URL="https://notes.example.com" LISTEN_ADDR=127.0.0.1 \
TRUSTED_PROXIES=127.0.0.1/32 \
./backend/keepcrumb
```

Generate each secret once with `openssl rand -base64 48` and keep it: do not generate new ones at every start.

---

## Mobile client (Android / iOS)

The mobile app is a self-contained Capacitor + Svelte SPA located in `mobile/`. It talks directly to a self-hosted Keepcrumb backend whose URL is configured at first launch.

### Mobile prerequisites

| Tool | Version | Notes |
|------|---------|-------|
| Node.js | ≥ 18 | |
| npm | ≥ 9 | |
| Java (JDK) | 17 or 21 | Android builds |
| Android Studio | latest stable | Android SDK, emulator |
| Xcode | ≥ 15 | macOS only, iOS builds |
| CocoaPods | latest | macOS only, iOS builds — `sudo gem install cocoapods` |

### Backend CORS configuration for mobile

Capacitor WebView origins (`https://localhost`, `http://localhost`, `capacitor://localhost`) are always allowed. Add other origins (exact scheme, host and port) with `ADDITIONAL_ALLOWED_ORIGINS`, for example the mobile Vite dev server:

```bash
export ADDITIONAL_ALLOWED_ORIGINS="http://localhost:5174"
```

### 1. Install dependencies

```bash
cd mobile
npm install
```

### 2. Build the web assets

```bash
npm run build
```

This produces a production bundle in `mobile/dist/`.

### 3. Capacitor configuration

`mobile/capacitor.config.ts` is already in the repository: `npx cap init` is not needed.

### 4. Add platforms (first time only)

```bash
# Android
npx cap add android

# iOS (macOS only)
npx cap add ios
```

### 5. Sync web assets to native projects

After every `npm run build`, run:

```bash
npm run cap:sync
# equivalent to: npx cap sync
```

This copies `dist/` into the native projects and installs any Capacitor plugin dependencies.

### 6. Run / develop

#### Android

```bash
# Open in Android Studio (then press ▶ to run on device or emulator)
npm run cap:android

# Or build and run on a connected device / running emulator
npm run build && npx cap sync android && npx cap run android

# Debug build allowed to use a plain-HTTP backend on the LAN
npm run cap:run:android:dev
```

`npm run cap:run:android` targets one specific device ID and SDK path: adapt it in `package.json` before using it.

Never publish a build made with `cap:run:android:dev`.

#### iOS (macOS only)

```bash
# Open in Xcode (then press ▶ to run)
npm run cap:ios

# Or run directly
npm run cap:run:ios
```

### Development workflow (live reload)

For iterative development without rebuilding and resyncing on every change:

```bash
# Terminal 1 – Vite dev server, reachable from the device
cd mobile && npm run dev -- --host --port 5174
# Note the network URL (e.g. http://192.168.x.x:5174)

# Terminal 2 – sync the native project in development mode
cd mobile && npm run build && CAP_DEV=1 npx cap sync
```

Add temporarily to the `server` block of `capacitor.config.ts`, keeping the other keys, then run from Android Studio or Xcode:

```ts
url: 'http://192.168.x.x:5174',   // DEV ONLY, remove before a release build
```

The backend must allow that origin, for example:

```bash
ADDITIONAL_ALLOWED_ORIGINS="http://192.168.x.x:5174" ./run.sh
```

`run.sh` sets `ADDITIONAL_ALLOWED_ORIGINS` itself, so edit that line in the script (or start the backend manually).

### Production build

```bash
cd mobile
npm run build
npm run cap:sync

# Then open IDE and run a Release build, or:
cd android && ./gradlew assembleRelease          # unsigned APK
cd android && ./gradlew bundleRelease            # AAB for Google Play
```

### First launch — server setup

On first launch the app shows a **Server Setup** screen: enter the address of your server (e.g. `https://notes.example.com`; `https://` is added if omitted). Release builds accept only HTTPS, apart from `localhost`. The address is saved with `@capacitor/preferences` and can be changed later in **Settings**; changing it signs you out.

Installations that previously used an `http://` address must switch to HTTPS.

### Mobile-specific auth flow

When the `X-Client-Type: capacitor` header is present, the backend returns the refresh token in the JSON response body (instead of an httpOnly cookie). The mobile client stores it in the platform keystore (iOS Keychain / Android Keystore) and sends it as a body field on `/api/auth/refresh` calls — no cookie dependency.

---

## Environment variables (backend)

| Variable                   | Default                        | Description                               |
|----------------------------|--------------------------------|-------------------------------------------|
| `PORT`                     | `8080`                         | HTTP listen port                          |
| `LISTEN_ADDR`              | *(all interfaces)*             | Interface to bind, e.g. `127.0.0.1` behind a local proxy |
| `WEB_DIR`                  | *(empty)*                      | Directory with the built web frontend (`frontend/build`). Empty: API only |
| `DB_PATH`                  | `./keepcrumb.db`                 | SQLite file path                          |
| `ATTACHMENTS_DIR`          | `./attachments`                | Directory where uploaded files are stored |
| `JWT_SECRET`               | **required**                   | Access token signing secret, ≥ 32 characters (`openssl rand -base64 48`) |
| `ACCESS_TOKEN_TTL_MINUTES` | `15`                           | Access token lifetime                     |
| `REFRESH_TOKEN_TTL_DAYS`   | `7`                            | Refresh token lifetime                    |
| `FRONTEND_URL`             | `http://localhost:5173`        | CORS allowed origin (web frontend)        |
| `ADDITIONAL_ALLOWED_ORIGINS` | *(empty)*                    | Extra CORS origins, comma-separated (e.g. `http://localhost,capacitor://localhost` for the mobile client) |
| `SETUP_TOKEN`              | *(generated)*                  | Token required to create the first admin. If unset, a one-time token is printed in the server log at first start |
| `VAULT_PEPPER`             | **required**                   | Server-side secret mixed into every vault key, ≥ 32 characters. Back it up |
| `MAX_UPLOAD_MB`            | `50`                           | Maximum size of one attachment |
| `TRUSTED_PROXIES`          | *(empty)*                      | CIDRs/IPs of reverse proxies whose `X-Forwarded-For` is trusted, e.g. `127.0.0.1/32,::1/128` |
| `COOKIE_SECURE`            | `true`                         | `Secure` flag on the refresh cookie and HSTS. Set `false` only for plain-HTTP development |
| `AUTH_RATE_LIMIT_PER_MIN`  | `20`                           | Requests/minute per IP on public auth endpoints |
| `API_RATE_LIMIT_PER_MIN`   | `200`                          | Requests/minute per IP on authenticated endpoints |

`./run.sh` and `./reset.sh` generate development secrets in `backend/.dev-secrets` (git-ignored). Never use that file in production.

Behind a reverse proxy set `TRUSTED_PROXIES`, otherwise all users share the proxy IP for rate limiting.

---

## Backups and secrets

Back up together:

1. the database (`DB_PATH`),
2. the attachments directory (`ATTACHMENTS_DIR`),
3. the configuration file, or at least `VAULT_PEPPER`.

> ⚠️ **If `VAULT_PEPPER` is lost or changed, every secret note becomes permanently unreadable.** Store it in your password manager or secret store, never in the database directory.

### Backup (server installation)

A short stop gives a consistent copy:

```sh
keepcrumbctl stop
tar -czf /root/keepcrumb-$(date +%Y%m%d).tar.gz -C / var/lib/keepcrumb etc/keepcrumb
keepcrumbctl start
```

The archive contains the secrets: encrypt it or store it somewhere safe.

### Restore

Full archive, on a system where keepcrumb is installed:

```sh
keepcrumbctl stop
mv /var/lib/keepcrumb /var/lib/keepcrumb.before-restore
tar -xzf /root/keepcrumb-YYYYMMDD.tar.gz -C /
chown -R keepcrumb:keepcrumb /var/lib/keepcrumb
chown root:keepcrumb /etc/keepcrumb /etc/keepcrumb/keepcrumb.env
keepcrumbctl start
```

Database only, from the copy made by an upgrade (attachments added after that copy are deleted at the next start):

```sh
keepcrumbctl stop
rm -f /var/lib/keepcrumb/keepcrumb.db*
cp /var/backups/keepcrumb/<date>/keepcrumb.db* /var/lib/keepcrumb/
chown keepcrumb:keepcrumb /var/lib/keepcrumb/keepcrumb.db*
keepcrumbctl start
```

### Upgrading from versions with a vault PIN

The vault now uses a password only. **This upgrade can make secret notes unreadable for good:**

- users who set a vault password keep access to their secret notes; their PIN stops working;
- users who set **only a PIN**, or never upgraded a vault from before the data-key format, lose access to their existing secret notes. The notes stay listed and can be deleted, and a new vault can be created.

Before upgrading, ask those users to set a vault password (in the old version) or to turn their secret notes back into normal ones. The only way back is to restore the database backup and run the previous version. Mobile apps must be rebuilt, because the vault API changed.

---

## Troubleshooting

| Symptom | Cause and fix |
|---------|---------------|
| Service does not start, log says `JWT_SECRET must be set` or `VAULT_PEPPER must be set` | missing or shorter than 32 characters in the configuration file |
| Log says `WEB_DIR: ... index.html: no such file` | frontend not built or wrong `WEB_DIR`; run the installer again |
| Log says `address already in use` | another program uses the port; change `PORT` and the proxy configuration |
| Login works, then you are signed out at the next reload | page opened over plain HTTP while `COOKIE_SECURE=true`; use HTTPS (or see the LAN section) |
| `invalid setup token` | the token changed at the last restart; run `keepcrumbctl token` again |
| Upload fails with a large file | raise `MAX_UPLOAD_MB` and the proxy's body size limit |
| Everybody gets `429 Too Many Requests` | `TRUSTED_PROXIES` does not include the proxy, so all users share one address |
| Secret notes cannot be unlocked after moving the server | `VAULT_PEPPER` differs from the original one |
| `423` when unlocking | too many wrong vault password attempts; wait for the time shown |
| Mobile app: "The server address must start with https://" | release builds require HTTPS |
| Mobile app cannot reach the server | check the address, the certificate, and that the proxy is reachable from the phone |

Start with `keepcrumbctl logs`.

---

## API overview

### Auth
| Method | Path                   | Auth | Description                                    |
|--------|------------------------|------|------------------------------------------------|
| POST   | `/api/auth/register`   | —    | Register a new user (if self-registration on)  |
| POST   | `/api/auth/login`      | —    | Login, returns access token + sets cookie      |
| POST   | `/api/auth/refresh`    | —    | Refresh access token via httpOnly cookie       |
| POST   | `/api/auth/logout`     | —    | Revoke the presented refresh token             |
| GET    | `/api/auth/me`         | JWT  | Get current user info                          |
| POST   | `/api/auth/vault`      | JWT  | Create the vault (`password`)                  |
| PATCH  | `/api/auth/vault`      | JWT  | Change the vault password (`old_password`, `new_password`) |

### Notes
| Method | Path                       | Auth | Description                                                         |
|--------|----------------------------|------|---------------------------------------------------------------------|
| GET    | `/api/notes`               | JWT  | List all notes (includes `attachment_count`; secret bodies omitted) |
| POST   | `/api/notes`               | JWT  | Create a note                                                       |
| GET    | `/api/notes/{id}`          | JWT  | Get a single note                                                   |
| PUT    | `/api/notes/{id}`          | JWT  | Update a note                                                       |
| DELETE | `/api/notes/{id}`          | JWT  | Delete a note                                                       |
| POST   | `/api/notes/{id}/unlock`   | JWT  | Decrypt and return the body of a secret note                        |

### Attachments
| Method | Path                            | Auth | Description                                       |
|--------|---------------------------------|------|---------------------------------------------------|
| POST   | `/api/notes/{id}/attachments`   | JWT  | Upload a file (multipart/form-data, max 50 MB)    |
| GET    | `/api/notes/{id}/attachments`   | JWT  | List attachments for a note                       |
| DELETE | `/api/attachments/{id}`         | JWT  | Delete an attachment (removes file from disk too) |
| GET    | `/api/attachments/{id}/content` | JWT  | Stream the file content (requires Bearer token)   |

### Admin (admin users only)
| Method | Path                    | Auth      | Description              |
|--------|-------------------------|-----------|--------------------------|
| GET    | `/api/admin/users`      | JWT+admin | List all users           |
| POST   | `/api/admin/users`      | JWT+admin | Create a user            |
| PUT    | `/api/admin/users/{id}` | JWT+admin | Update a user            |
| DELETE | `/api/admin/users/{id}` | JWT+admin | Delete a user (cascades) |

---

## Secret notes — how it works

1. The user creates a vault with a **vault password** of at least 6 characters (`POST /api/auth/vault`). The server generates a random 32-byte data key (DEK)
2. The DEK is stored encrypted with a key derived from the password: `HMAC-SHA256(VAULT_PEPPER, Argon2id(password, salt))`. Changing the password (`PATCH /api/auth/vault`) re-encrypts only the DEK
3. Secret note bodies are encrypted with the DEK using **AES-256-GCM**
4. Listing or fetching notes **never returns secret bodies** (`body: null`, `is_locked: true`)
5. `POST /api/notes/{id}/unlock` verifies the password (field `credential`) by unwrapping the DEK and returns the plaintext **only in that response**
6. A wrong password returns `403`; after 5 consecutive failures the vault locks (`423`, `Retry-After`) for 1 minute, doubling up to 24 hours

---

## Attachments — how it works

- Files are streamed to disk inside `ATTACHMENTS_DIR` under a random filename (the original name is preserved in the DB only)
- Downloads support HTTP Range requests; HTML, SVG and other active content is always served as `application/octet-stream`
- Files left on disk with no database row are removed at startup
- The serve endpoint (`GET /api/attachments/{id}/content`) requires a valid `Authorization: Bearer` header — direct `<img src>` or `<audio src>` tags cannot be used; the frontend fetches the file with the auth header and creates a temporary `blob:` URL via `URL.createObjectURL()`
- Deleting a note cascades to all its attachments (both DB rows and files on disk)
- Deleting a user cascades to all their notes and attachments
