import type { CapacitorConfig } from '@capacitor/cli';

// CAP_DEV=1 lets a debug build talk to a plain-HTTP backend on the LAN.
// Never publish a build synced with CAP_DEV=1.
const dev = process.env.CAP_DEV === '1';

const config: CapacitorConfig = {
    appId: 'com.keepcrumb.app',
    appName: 'Keepcrumb',
    webDir: 'build-app',
    server: dev ? { cleartext: true } : {},
    android: {
        allowMixedContent: dev
    },
    plugins: {
        // Injects --safe-area-inset-* on WebViews whose env() values are wrong.
        SystemBars: {
            insetsHandling: 'css',
            initialViewportFitValueHint: 'cover'
        }
    }
};

export default config;
