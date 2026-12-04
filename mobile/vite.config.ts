import { svelte, vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';
import { resolve } from 'path';

export default defineConfig({
    plugins: [
        svelte({
            preprocess: vitePreprocess()
        }),
        {
            // The backend URL is chosen at runtime, so connect-src cannot list it.
            // HTTPS everywhere in release builds; plain HTTP only in dev builds.
            name: 'csp-connect-src',
            transformIndexHtml(html: string, ctx: { server?: unknown }) {
                const allowHttp = ctx.server !== undefined || process.env.VITE_ALLOW_HTTP === '1';
                return html.replace('%CSP_CONNECT%', allowHttp ? "'self' https: http: ws:" : "'self' https: http://localhost:* http://127.0.0.1:*");
            }
        }
    ],
    resolve: {
        alias: {
            '$lib': resolve('./src/lib')
        }
    },
    base: './',
    test: {
        environment: 'jsdom',
        include: ['src/**/*.test.ts']
    },
    build: {
        outDir: 'dist',
        emptyOutDir: true
    }
});
