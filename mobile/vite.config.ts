import { svelte, vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';
import { resolve } from 'path';

export default defineConfig({
    plugins: [
        svelte({
            preprocess: vitePreprocess()
        })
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
