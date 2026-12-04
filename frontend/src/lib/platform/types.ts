/**
 * What differs between the web app (served by the Keepcrumb server) and the
 * Capacitor app. Import the implementation as `$platform`.
 */
export interface Platform {
    readonly isNative: boolean;
    /** Base address of the API. */
    apiBase(): Promise<string>;
    /** Headers added to every request. */
    readonly headers: Record<string, string>;
    readonly credentials: RequestCredentials;
    /** Where the refresh token lives; null when the browser keeps it in a cookie. */
    readonly session: {
        load(): Promise<string | null>;
        save(token: string): Promise<void>;
        clear(): Promise<void>;
    } | null;
    /** The server chosen by the user; null when the app is served by its server. */
    readonly server: {
        get(): Promise<string | null>;
        set(url: string): Promise<void>;
    } | null;
    /** Matches the system bars to the theme; null in the browser. */
    readonly setDarkBars: ((dark: boolean) => void) | null;
    /** The hardware back button; null in the browser. */
    readonly backButton: {
        listen(handler: (canGoBack: boolean) => void): () => void;
        exit(): void;
    } | null;
    /** Hands a file to the user. */
    saveFile(blob: Blob, name: string): Promise<void>;
}
