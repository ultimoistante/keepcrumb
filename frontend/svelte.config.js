import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

// `npm run build:app` builds the same sources for the Capacitor shell.
const app = process.env.KEEPCRUMB_TARGET === 'app';

// The app talks to a server chosen at run time, so its address cannot be listed:
// HTTPS anywhere; plain HTTP only on this device, or in development builds.
const connect = !app
    ? ['self']
    : process.env.VITE_ALLOW_HTTP === '1'
      ? ['self', 'https:', 'http:', 'ws:']
      : ['self', 'https:', 'http://localhost:*', 'http://127.0.0.1:*'];

/** @type {import('@sveltejs/kit').Config} */
const config = {
    preprocess: vitePreprocess(),
    kit: {
        // A single fallback page: every route is resolved in the browser.
        adapter: adapter({ fallback: 'index.html', pages: app ? 'build-app' : 'build', assets: app ? 'build-app' : 'build' }),
        alias: { $platform: app ? 'src/lib/platform/native.ts' : 'src/lib/platform/web.ts' },
        csp: {
            mode: 'hash', // static build: the policy ships in a <meta> tag
            directives: {
                'default-src': ['self'],
                'script-src': ['self'],
                'style-src': ['self', 'unsafe-inline'], // Svelte transitions and TipTap set inline styles
                'img-src': ['self', 'data:', 'blob:'],
                'media-src': ['self', 'blob:'],
                'font-src': ['self', 'data:'],
                'connect-src': connect,
                'object-src': ['none'],
                'base-uri': ['self'],
                'form-action': ['self'],
                'frame-ancestors': ['none'] // ignored in <meta>; the server sends it as a header
            }
        }
    }
};

export default config;
