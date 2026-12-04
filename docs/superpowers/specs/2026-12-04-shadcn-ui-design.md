# Web UI redesign with shadcn-svelte — design

Date: 2026-12-04. Status: approved by the user.

## Goal
A modern, consistent web interface built on shadcn-svelte, fixing the defects found in the audit.

## Decisions
- Stack unchanged: Svelte 4, Tailwind 3, SvelteKit static build. shadcn-svelte line for Svelte 4.
- Two independent theme settings, both stored in the browser:
  - mode: light, dark, system (`localStorage.theme`, existing);
  - palette: crumb (default), zinc, teal (`localStorage.palette`), applied as `data-palette` on `<html>`.
- The logo stays orange in every palette.
- Components in `frontend/src/lib/components/ui/`: button, input, label, card, dialog, alert-dialog,
  dropdown-menu, sheet, switch, checkbox, badge, table, tooltip; toasts replace `alert()`.
- Icons: lucide-svelte.
- Layout: one app shell (sidebar, off-canvas on phones; top bar with search and Ctrl+K, theme, New note)
  for home, Settings and Users. Login, register and setup share one centred card with the logo.
- Note cards: natural height, colour as a dot, short date, actions reachable on touch.
- Sidebar filters: All notes, Pinned, Secret, tags (client side only).
- Users page shows cards instead of a table on phones.
- Large files are split where touched. No change to API, backend, vault or sanitising behaviour.

## Defects to fix
1. Web unusable on phones.  2. FAB invisible in light mode.  3. Note body unreadable in dark mode.
4. Primary colour contrast about 2:1.  5. Users page clipped on phones.  6. Note actions hover-only.

## Out of scope
Capacitor app, Svelte 5, Tailwind 4, backend.

## Verification
Existing tests; svelte-check without errors; automated contrast check of the palette tokens (WCAG AA,
4.5:1 for text); main flows in headless Chrome under the CSP; screenshots of every page in the six
combinations, desktop and phone.
