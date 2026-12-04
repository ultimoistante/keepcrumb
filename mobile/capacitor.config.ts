import { CapacitorConfig } from '@capacitor/cli';

// CAP_DEV=1 lets a debug build talk to a plain-HTTP backend on the LAN.
// Never publish a build synced with CAP_DEV=1.
const dev = process.env.CAP_DEV === '1';

const config: CapacitorConfig = {
    appId: 'com.keepcrumb.app',
    appName: 'Keepcrumb',
    webDir: 'dist',
    server: {
        // https is the Capacitor 6 default; the WebView origin becomes https://localhost
        // (already allowed by the backend CORS defaults since Fase 1).
        androidScheme: 'https',
        ...(dev ? { cleartext: true } : {})
    },
    android: {
        allowMixedContent: dev
    },
    plugins: {
        StatusBar: {
            style: 'DEFAULT',
            backgroundColor: '#0f172a'
        }
    }
};

export default config;
