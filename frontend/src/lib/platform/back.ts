/** What the Android back button can act on. */
export interface BackContext {
    overlayOpen: boolean;
    path: string;
    canGoBack: boolean;
    closeOverlay(): void;
    goBack(): void;
    goHome(): void;
    exit(): void;
}

/** Pages where going back means leaving: going further would bounce straight back. */
const ROOTS = ['/', '/login', '/setup'];

export function handleBack(c: BackContext): void {
    if (c.overlayOpen) c.closeOverlay();
    else if (ROOTS.includes(c.path)) c.exit();
    else if (c.canGoBack) c.goBack();
    else c.goHome();
}
