import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/** @type {import('@sveltejs/kit').Config} */
const config = {
    preprocess: vitePreprocess(),
    kit: {
        // A single fallback page: every route is resolved in the browser.
        adapter: adapter({ fallback: 'index.html' }),
        csp: {
            mode: 'hash', // static build: the policy ships in a <meta> tag
            directives: {
                'default-src': ['self'],
                'script-src': ['self'],
                'style-src': ['self', 'unsafe-inline'], // Svelte transitions and TipTap set inline styles
                'img-src': ['self', 'data:', 'blob:'],
                'media-src': ['self', 'blob:'],
                'font-src': ['self', 'data:'],
                'connect-src': ['self'],
                'object-src': ['none'],
                'base-uri': ['self'],
                'form-action': ['self'],
                'frame-ancestors': ['none'] // ignored in <meta>; the server sends it as a header
            }
        }
    }
};

export default config;
