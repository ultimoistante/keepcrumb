# One frontend for web, Android and PWA — design

Date: 2026-12-04. Status: approved by the user, including the downloads.

## Goal
Remove the duplicated mobile interface. `frontend/` is the only UI; Capacitor 8 packages it for
Android; the web app becomes installable (PWA). No install base exists, so nothing is migrated.

## Structure
- Capacitor and `android/` live in `frontend/`. `npm run build` writes `build/` (web);
  `npm run build:app` writes `build-app/`, with a CSP that allows the server chosen at run time.
- Native differences sit behind `$platform`, an alias resolved at build time to
  `lib/platform/web.ts` or `lib/platform/native.ts`:

| | Web | App |
|---|---|---|
| API address | `/api` | server chosen by the user |
| Session | httpOnly cookie | refresh token in secure storage (the backend already supports it) |
| First start | | "Server" screen, also reachable from Settings; changing server drops the session |
| Attachments | browser download | saved to the cache and shared (Filesystem, Share) |
| Back button | | closes the open dialog, then goes back, then leaves the app |

- The backend does not change (except, if needed, the MIME type of the web manifest).

## Narrow screens (browser and app)
Bottom bar (Notes, Settings, Users for admins), floating "new note" button, full-screen note and
user dialogs. The drawer stays for filters and tags. Desktop is unchanged.

## Android
Regenerated with Capacitor 8, same application id. No cleartext traffic or data backup in release
builds; microphone permission added.

## PWA
Manifest and icons. No service worker, no offline mode.

## Errors
Unreachable server (app): message with "retry" and "change server". Expired session: sign-in page.
Refused microphone or failed save: a notice.

## Order (one commit each)
1. Platform layer and server screen (tests first)
2. Narrow-screen interface
3. Android project (Capacitor 8)
4. Native behaviour
5. PWA
6. Remove `mobile/`; README and scripts

## Verification
Tests, svelte-check, headless browser flows on the web build (also at 390 px) and on the app build,
`gradlew assembleDebug` and the emulator (needs JDK 21). No physical phone.
