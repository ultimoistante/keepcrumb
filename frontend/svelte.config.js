import adapter from '@sveltejs/adapter-auto';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';

/** @type {import('@sveltejs/kit').Config} */
const config = {
    preprocess: vitePreprocess(),
    kit: {
        adapter: adapter(),
        csp: {
            mode: 'auto', // hashes for prerendered pages, nonces for SSR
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
                'frame-ancestors': ['none']
            }
        }
    }
};

export default config;
