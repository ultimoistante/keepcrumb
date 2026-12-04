# Migration to Svelte 5 — design

Date: 2026-12-04. Status: approved by the user (target server: Debian 13).

## Web
Svelte 5, current SvelteKit 2, Vite 6, Tailwind 4, shadcn-svelte on bits-ui 2, `@lucide/svelte`,
`svelte-sonner` 1. All components in runes mode: `$state`, `$derived`, `$props`, callback props
instead of dispatched events, snippets instead of slots. Global state stays in Svelte stores.
`ui/` components regenerated from the official registry, local changes (dialog surface, overlay)
re-applied. Look and behaviour unchanged: same three palettes and layout.

## Mobile
Svelte 5, Vite 6, `svelte-spa-router` 5, runes. Stays on Tailwind 3: the UI is mostly its own CSS,
Tailwind 4 needs a recent WebView and no device is available for testing. No redesign.

## Deployment
Building needs Node 20 or newer (Debian 13 and current Alpine ship it). `install.sh` and README updated.

## Verification
Existing tests; svelte-check without errors; builds; the headless browser flows under the CSP;
screenshots in the six combinations compared with the ones taken before the migration; mobile flows
in a desktop browser. Not tested on a physical device.

## Order (one commit each)
Web dependencies and conversion; Tailwind 4 and components; mobile; deployment and README.
