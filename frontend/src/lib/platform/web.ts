import type { Platform } from './types';

export const platform: Platform = {
    isNative: false,
    apiBase: async () => '/api',
    headers: {},
    credentials: 'include', // send the httpOnly refresh cookie
    session: null,
    server: null,
    setDarkBars: null,
    backButton: null,
    async saveFile(blob, name) {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = name;
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 10_000);
    }
};
