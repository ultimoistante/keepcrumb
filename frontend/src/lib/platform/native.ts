import { App } from '@capacitor/app';
import { SystemBars, SystemBarsStyle } from '@capacitor/core';
import { SecureStorage } from '@aparajita/capacitor-secure-storage';
import { Directory, Filesystem } from '@capacitor/filesystem';
import { Preferences } from '@capacitor/preferences';
import { Share } from '@capacitor/share';
import { safeFileName, toBase64 } from './files';
import type { Platform } from './types';

const SERVER_KEY = 'keepcrumb_server_url';
const TOKEN_KEY = 'keepcrumb_refresh_token';

async function serverUrl(): Promise<string | null> {
    const { value } = await Preferences.get({ key: SERVER_KEY });
    return value || null;
}

export const platform: Platform = {
    isNative: true,
    async apiBase() {
        const url = await serverUrl();
        if (!url) throw new Error('Server address not configured');
        return `${url}/api`;
    },
    // Tells the backend to return the refresh token in the response body.
    headers: { 'X-Client-Type': 'capacitor' },
    credentials: 'omit',
    session: {
        async load() {
            const value = await SecureStorage.get(TOKEN_KEY);
            return typeof value === 'string' && value ? value : null;
        },
        save: async (token) => void (await SecureStorage.set(TOKEN_KEY, token)),
        clear: async () => void (await SecureStorage.remove(TOKEN_KEY))
    },
    server: {
        get: serverUrl,
        set: (url) => Preferences.set({ key: SERVER_KEY, value: url })
    },
    // The style names the background: "dark" gives light icons.
    setDarkBars: (dark) => void SystemBars.setStyle({ style: dark ? SystemBarsStyle.Dark : SystemBarsStyle.Light }),
    backButton: {
        listen(handler) {
            const listener = App.addListener('backButton', ({ canGoBack }) => handler(canGoBack));
            return () => void listener.then((l) => l.remove());
        },
        exit: () => void App.exitApp()
    },
    async saveFile(blob, name) {
        // A WebView ignores download links: write the file and offer it to other apps.
        const { uri } = await Filesystem.writeFile({
            path: safeFileName(name),
            data: await toBase64(blob),
            directory: Directory.Cache
        });
        try {
            await Share.share({ title: name, files: [uri] });
        } catch (e) {
            if (!(e instanceof Error && /cancel/i.test(e.message))) throw e;
        }
    }
};
