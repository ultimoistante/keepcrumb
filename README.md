![image info](./images/logo_big.svg)

A privacy-focused, multi-user note-taking app with a **Go** backend, a **SvelteKit + Tailwind** web frontend, and a **Capacitor + Svelte** mobile app for Android and iOS.

---

## Features

- **Rich text editor** — TipTap-powered editor with a toolbar (headings, bold/italic/strikethrough, links, bullet/ordered/task lists, tables, code blocks, blockquotes, emoji picker, undo/redo) and a table context toolbar
- **Secret notes** — body encrypted at rest with **AES-256-GCM** using a per-user random data key. The data key is stored wrapped once per vault credential (PIN and/or password), with a key derived via **Argon2id** and a server-side pepper (`VAULT_PEPPER`). PIN and password unlock the same notes; after 5 wrong attempts the vault locks with exponential back-off. Encryption is **server-side**: the server sees the plaintext while unlocking. Attachments of secret notes are **not** encrypted.
- **File attachments** — attach any file to a note; images are shown as clickable thumbnails with a full-size lightbox and download button; audio files are played back inline with an HTML5 player
- **Voice memos** — record audio directly from the note editor; saved as an attachment
- **Note references** — insert links to other notes via the bottom bar picker
- **Multi-user** — single SQLite database with per-user data isolation
- **Admin user management** — admin users can create, edit and delete accounts from the admin page (useful when self-registration is disabled)
- **Auth** — JWT access tokens (15 min) + httpOnly refresh tokens (7 days), auto-rotated; mobile client uses refresh token stored in the platform keystore (iOS Keychain / Android Keystore) instead of httpOnly cookie
- **Pinning, search, color labels, tags**
- **Note cards** — show last-modified timestamp, attachment count badge, secret/pinned badges
- **Light / dark theme** with system preference detection
- **Mobile app** — full feature parity native Android/iOS app built with Capacitor; runtime-configurable server URL; bottom-tab navigation; touch-optimised UI (bottom-sheet modals, scrollable editor toolbar, long-press detection)

---

## Project structure

```
migajas/
├── backend/                 Go API (chi router, SQLite/sqlx, bcrypt, Argon2id, AES-GCM)
│   ├── config/              Environment config
│   ├── database/            SQLite connection & schema migrations
│   ├── models/              User, Note & Attachment structs
│   ├── handlers/            HTTP handlers (auth, notes, attachments, admin)
│   ├── middleware/          JWT auth middleware
│   ├── utils/               Crypto helpers (AES-GCM, Argon2id, bcrypt, JWT)
│   └── main.go              Entry point + router
├── frontend/                SvelteKit web app
│   └── src/
│       ├── routes/          Pages: / (home), /login, /register, /settings, /admin, /setup
│       └── lib/
│           ├── api/         Typed API client with auto-refresh
│           ├── stores/      Auth, notes, tags, theme Svelte stores
│           └── components/  RichEditor, NoteCard, NoteModal, UnlockModal
└── mobile/                  Capacitor + Svelte mobile app (Android / iOS)
    └── src/
        ├── App.svelte        Root shell: init flow, routing, bottom tab bar
        ├── routes/           HomeRoute, LoginRoute, RegisterRoute, SetupRoute,
        │                     SettingsRoute, AdminRoute
        └── lib/
            ├── api/          Typed API client (adds X-Client-Type: capacitor header)
            ├── serverConfig.ts  Runtime server URL stored in @capacitor/preferences
            ├── stores/       Auth, notes, tags, theme stores (no SvelteKit deps)
            └── components/   RichEditor, NoteCard, NoteModal, UnlockModal,
                              BottomTabBar, ServerSetup
```

---

## Running in development

### Prerequisites

- Go ≥ 1.21, GCC (for `go-sqlite3`)
- Node.js ≥ 18, npm

### Quick start

```bash
chmod +x run.sh
./run.sh
```

Builds the backend binary (`migajas-backend`) and starts it on `:8080`, then starts the SvelteKit dev server on `:5173`.  
Open **http://localhost:5173** in your browser.

### Other scripts

| Script | Description |
|--------|-------------|
| `./stop.sh` | Stop both servers |
| `./restart.sh` | Stop and restart both servers |
| `./reset.sh` | Delete the database, rebuild and restart the backend (fresh state) |

### Separate terminals

```bash
# Terminal 1 – backend
. scripts/dev-env.sh
cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o migajas-backend . && ./migajas-backend

# Terminal 2 – frontend
cd frontend && npm run dev
```

---

## Mobile client (Android / iOS)

The mobile app is a self-contained Capacitor + Svelte SPA located in `mobile/`. It talks directly to a self-hosted Migajas backend whose URL is configured at first launch.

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

### 3. Initialise Capacitor (first time only)

```bash
npx cap init "Migajas" "com.migajas.app" --web-dir dist
```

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

# Or run directly on a connected device / running emulator
npm run cap:run:android
```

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
# Terminal 1 – start Vite dev server
cd mobile && npm run dev
# Note the dev server URL (e.g. http://192.168.x.x:5173)

# Terminal 2 – build once so native projects are up to date
cd mobile && npm run build && npm run cap:sync
```

Then open the native project in Android Studio or Xcode, edit `capacitor.config.ts` temporarily to point the `server.url` at the Vite dev server, and run on device:

```ts
// capacitor.config.ts — DEV ONLY, revert before final build
server: {
    url: 'http://192.168.x.x:5173',
    cleartext: true
}
```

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

On first launch the app shows a **Server Setup** screen where the user enters the URL of their Migajas backend (e.g. `https://notes.example.com`). The URL is stored securely in `@capacitor/preferences` and re-used on subsequent launches. It can be changed later from **Settings → Server**.

### Mobile-specific auth flow

When the `X-Client-Type: capacitor` header is present, the backend returns the refresh token in the JSON response body (instead of an httpOnly cookie). The mobile client stores it in the platform keystore (iOS Keychain / Android Keystore) and sends it as a body field on `/api/auth/refresh` calls — no cookie dependency.

---

## Environment variables (backend)

| Variable                   | Default                        | Description                               |
|----------------------------|--------------------------------|-------------------------------------------|
| `PORT`                     | `8080`                         | HTTP listen port                          |
| `DB_PATH`                  | `./migajas.db`                 | SQLite file path                          |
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

## Backups & secrets

Back up together: the SQLite database (`DB_PATH`), the attachments directory (`ATTACHMENTS_DIR`) and the value of `VAULT_PEPPER`.

> ⚠️ **If `VAULT_PEPPER` is lost or changed, every secret note becomes permanently unreadable.** Store it in your password manager or secret store, never in the database directory.

Upgrading from a version before the vault v2: each user with secret notes is asked once, in Settings, to enter their current PIN and/or password to upgrade the vault.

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
| POST   | `/api/auth/vault`      | JWT  | Create the vault (first PIN or password)       |
| PATCH  | `/api/auth/vault`      | JWT  | Add or replace PIN / vault password            |
| POST   | `/api/auth/vault/migrate` | JWT | Upgrade a vault created by an older version |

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

1. The user creates a vault with a **PIN** (4–8 digits) or a **vault password** (`POST /api/auth/vault`). The server generates a random 32-byte data key (DEK)
2. The DEK is stored encrypted with a key derived from the credential: `HMAC-SHA256(VAULT_PEPPER, Argon2id(credential, salt))`. A second credential wraps the same DEK (`PATCH /api/auth/vault`)
3. Secret note bodies are encrypted with the DEK using **AES-256-GCM**
4. Listing or fetching notes **never returns secret bodies** (`body: null`, `is_locked: true`)
5. `POST /api/notes/{id}/unlock` verifies the credential by unwrapping the DEK and returns the plaintext **only in that response**
6. A wrong credential returns `403`; after 5 consecutive failures the vault locks (`423`, `Retry-After`) for 1 minute, doubling up to 24 hours

---

## Attachments — how it works

- Files are streamed to disk inside `ATTACHMENTS_DIR` under a random filename (the original name is preserved in the DB only)
- Downloads support HTTP Range requests; HTML, SVG and other active content is always served as `application/octet-stream`
- Files left on disk with no database row are removed at startup
- The serve endpoint (`GET /api/attachments/{id}/content`) requires a valid `Authorization: Bearer` header — direct `<img src>` or `<audio src>` tags cannot be used; the frontend fetches the file with the auth header and creates a temporary `blob:` URL via `URL.createObjectURL()`
- Deleting a note cascades to all its attachments (both DB rows and files on disk)
- Deleting a user cascades to all their notes and attachments
