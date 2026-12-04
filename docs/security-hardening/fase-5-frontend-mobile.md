# Fase 5 — Frontend web e app mobile

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans. Step con checkbox (`- [ ]`).

**Obiettivo:**
- aggiornare le dipendenze vulnerabili (Capacitor critiche, ProseMirror XSS, markdown-it/linkify DoS);
- sanitizzare l'HTML delle note prima di `{@html}`;
- costruire i riferimenti alle note senza interpolare HTML;
- far funzionare il download degli allegati (oggi 401);
- impedire i loop di retry;
- salvare il refresh token mobile in Keychain/Keystore;
- irrigidire la config Capacitor e aggiungere una CSP;
- correggere il testo che promette una cifratura "end-to-end".

**Architettura:** un modulo `sanitize.ts` (DOMPurify) in ciascun client, coperto da test Vitest. Le modifiche al resto sono puntuali nei componenti. Il codice web e mobile resta duplicato come oggi; unificarlo è fuori scopo (vedi README del piano).

**Tech stack:** SvelteKit 2 / Svelte 4, Vite 5, Capacitor 6, TipTap 2, DOMPurify 3, Vitest 2 + jsdom, `@aparajita/capacitor-secure-storage`.

**Prerequisiti:** Fasi 1–3 completate. La Fase 5 dipende dalla Fase 1, perché `https://localhost` deve essere tra gli origin CORS consentiti. Dalla Fase 4 è indipendente.

---

## Mappa dei file

| File | Azione | Responsabilità |
|------|--------|----------------|
| `frontend/package.json`, `mobile/package.json` (+ lock) | Modify | Aggiornamenti, DOMPurify, Vitest, secure storage |
| `frontend/vite.config.ts`, `mobile/vite.config.ts` | Modify | Config Vitest; placeholder CSP mobile |
| `frontend/src/lib/sanitize.ts`, `mobile/src/lib/sanitize.ts` | Create | Sanitizzazione HTML |
| `frontend/src/lib/sanitize.test.ts`, `mobile/src/lib/sanitize.test.ts` | Create | Test |
| `frontend/src/lib/components/NoteCard.svelte`, `NoteModal.svelte`, `RichEditor.svelte` | Modify | `{@html}` sanitizzato, riferimenti sicuri, download |
| `mobile/src/lib/components/NoteCard.svelte`, `NoteModal.svelte`, `RichEditor.svelte` | Modify | Idem |
| `frontend/src/lib/api/client.ts`, `mobile/src/lib/api/client.ts` | Modify | Retry limitato, `download()`, secure storage (mobile) |
| `mobile/src/lib/serverUrl.ts` (+ test) | Create | Validazione dell'URL del server |
| `mobile/src/lib/components/ServerSetup.svelte` | Modify | Usa la validazione |
| `mobile/capacitor.config.ts` | Modify | `https`, niente `allowNavigation` |
| `mobile/index.html` | Modify | CSP |
| `frontend/svelte.config.js` | Modify | CSP |

---

### Task 5.1: Aggiornare le dipendenze vulnerabili

**Files:**
- Modify: `frontend/package.json`, `frontend/package-lock.json`
- Modify: `mobile/package.json`, `mobile/package-lock.json`

- [ ] **Step 1: Fotografare lo stato attuale**

Run: `cd frontend && npm audit --omit=dev 2>&1 | tail -3; cd ../mobile && npm audit --omit=dev 2>&1 | tail -3`
Expected: `4 vulnerabilities (1 moderate, 3 high)` (frontend) e `6 vulnerabilities (1 moderate, 3 high, 2 critical)` (mobile). I numeri possono essere aumentati da allora.

- [ ] **Step 2: Fix senza cambi di major**

Run: `cd frontend && npm audit fix && cd ../mobile && npm audit fix`

- [ ] **Step 3: Verificare quello che resta**

Run: `cd frontend && npm audit --omit=dev; cd ../mobile && npm audit --omit=dev`
Expected: `found 0 vulnerabilities`. Se resta una vulnerabilità che richiede `--force` (cambio di major), **non** usare `--force` alla cieca. Aggiornare a mano solo quel pacchetto all'ultima minor/patch della stessa major (per esempio `npm install @capacitor/android@^6 @capacitor/ios@^6 @capacitor/core@^6 @capacitor/cli@^6`) e ripetere l'audit. Se serve davvero una nuova major, annotarla come follow-up separato.

- [ ] **Step 4: Build**

Run: `cd frontend && npm run build 2>&1 | tail -3 && cd ../mobile && npm run build 2>&1 | tail -3 && npx cap sync 2>&1 | tail -3`
Expected: tre comandi senza errori.

- [ ] **Step 5: Prova manuale dell'editor** (`./restart.sh`)

Aprire una nota, scrivere testo con grassetto, una lista di task, una tabella e un link, poi incollare del testo HTML da una pagina web. Tutto deve funzionare come prima.

- [ ] **Step 6: Commit**

```bash
git add frontend/package.json frontend/package-lock.json mobile/package.json mobile/package-lock.json
git commit -m "chore(deps): fix vulnerable Capacitor, ProseMirror, markdown-it, linkify-it"
```

---

### Task 5.2: Sanitizzare l'HTML delle note

`{@html note.body}` compare in `frontend/src/lib/components/NoteCard.svelte:80`, `frontend/src/lib/components/NoteModal.svelte:341`, `mobile/src/lib/components/NoteCard.svelte:83`, `mobile/src/lib/components/NoteModal.svelte:305`.

**Files:**
- Modify: `frontend/package.json`, `frontend/vite.config.ts`
- Create: `frontend/src/lib/sanitize.ts`, `frontend/src/lib/sanitize.test.ts`
- Modify: i quattro componenti sopra
- Stessi file in `mobile/`

- [ ] **Step 1: Installare le dipendenze (web)**

Run: `cd frontend && npm install dompurify@^3 && npm install -D vitest@^2 jsdom@^25`

In `frontend/package.json`, sezione `scripts`, aggiungere `"test": "vitest run"`.

Sostituire `frontend/vite.config.ts` con:

```ts
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
    plugins: [sveltekit()],
    server: {
        proxy: {
            '/api': 'http://localhost:8080'
        }
    },
    test: {
        environment: 'jsdom',
        include: ['src/**/*.test.ts']
    }
});
```

- [ ] **Step 2: Scrivere il test che fallisce** `frontend/src/lib/sanitize.test.ts`

```ts
import { describe, expect, it } from 'vitest';
import { sanitizeHtml } from './sanitize';

describe('sanitizeHtml', () => {
    it('removes scripts and event handlers', () => {
        const out = sanitizeHtml('<p onclick="x()">hi</p><script>alert(1)</script><img src="x" onerror="alert(1)">');
        expect(out).not.toMatch(/script|onclick|onerror/i);
        expect(out).toContain('<p>hi</p>');
    });

    it('drops javascript: links, keeps note references and https links', () => {
        const out = sanitizeHtml(
            '<a href="javascript:alert(1)">a</a><a href="#note-abc">b</a><a href="https://x.io">c</a>'
        );
        expect(out).not.toContain('javascript:');
        expect(out).toContain('href="#note-abc"');
        expect(out).toContain('href="https://x.io"');
        expect(out).toContain('rel="noopener noreferrer nofollow"');
    });

    it('keeps TipTap task lists and tables', () => {
        const html =
            '<ul data-type="taskList"><li data-type="taskItem" data-checked="true"><label><input type="checkbox" checked="checked"><span></span></label><div><p>done</p></div></li></ul>' +
            '<table><tbody><tr><td><p>c</p></td></tr></tbody></table>';
        const out = sanitizeHtml(html);
        expect(out).toContain('data-type="taskItem"');
        expect(out).toContain('type="checkbox"');
        expect(out).toContain('<table>');
    });

    it('removes iframes, forms and style elements', () => {
        const out = sanitizeHtml('<iframe src="//x"></iframe><form action="//x"><b>b</b></form><style>*{}</style>');
        expect(out).not.toMatch(/iframe|<form|<style/i);
        expect(out).toContain('<b>b</b>');
    });

    it('returns an empty string for null/undefined', () => {
        expect(sanitizeHtml(null)).toBe('');
        expect(sanitizeHtml(undefined)).toBe('');
    });
});
```

- [ ] **Step 3: Eseguire per vederlo fallire**

Run: `cd frontend && npm test 2>&1 | tail -5`
Expected: FAIL `Failed to resolve import "./sanitize"`.

- [ ] **Step 4: Implementare** `frontend/src/lib/sanitize.ts`

```ts
import DOMPurify from 'dompurify';

// Allowed link targets: web links, mail, and internal note references.
const SAFE_HREF = /^(?:https?:|mailto:|#note-)/i;

let hooksInstalled = false;

function installHooks() {
    if (hooksInstalled) return;
    hooksInstalled = true;
    DOMPurify.addHook('afterSanitizeAttributes', (node) => {
        if (node.tagName !== 'A') return;
        const href = node.getAttribute('href') ?? '';
        if (!SAFE_HREF.test(href)) {
            node.removeAttribute('href');
            return;
        }
        if (!href.startsWith('#')) {
            node.setAttribute('target', '_blank');
            node.setAttribute('rel', 'noopener noreferrer nofollow');
        }
    });
}

/**
 * Sanitises note HTML before it is rendered with {@html}. Keeps what TipTap
 * produces (lists, task lists, tables, code, links, data-* attributes) and
 * strips scripts, event handlers, dangerous URLs, iframes, forms and <style>.
 * On the server (SSR) it returns '' — note bodies are never rendered there.
 */
export function sanitizeHtml(html: string | null | undefined): string {
    if (!html) return '';
    if (typeof window === 'undefined') return '';
    installHooks();
    return DOMPurify.sanitize(html, {
        USE_PROFILES: { html: true },
        FORBID_TAGS: ['style', 'form', 'iframe', 'object', 'embed']
    });
}
```

- [ ] **Step 5: Eseguire il test**

Run: `cd frontend && npm test 2>&1 | tail -5`
Expected: `5 passed`.

- [ ] **Step 6: Usarlo nei componenti web**

- `frontend/src/lib/components/NoteCard.svelte`: aggiungere `import { sanitizeHtml } from "$lib/sanitize";` nello `<script>` e sostituire `{@html note.body}` con `{@html sanitizeHtml(note.body)}`.
- `frontend/src/lib/components/NoteModal.svelte`: stesso import; sostituire `{@html body}` con `{@html sanitizeHtml(body)}`.
- Controllo: `grep -rn "@html" frontend/src`. Ogni occorrenza deve passare da `sanitizeHtml(`.

- [ ] **Step 7: Mobile: stessi passi**

Run: `cd mobile && npm install dompurify@^3 && npm install -D vitest@^2 jsdom@^25`

In `mobile/package.json` aggiungere lo script `"test": "vitest run"`. In `mobile/vite.config.ts` cambiare l'import in `import { defineConfig } from 'vitest/config';` e aggiungere alla config, accanto a `build`:

```ts
    test: {
        environment: 'jsdom',
        include: ['src/**/*.test.ts']
    },
```

Copiare `frontend/src/lib/sanitize.ts` e `frontend/src/lib/sanitize.test.ts` **identici** in `mobile/src/lib/`. In `mobile/src/lib/components/NoteCard.svelte` e `mobile/src/lib/components/NoteModal.svelte` importare `sanitizeHtml` da `"$lib/sanitize"` e avvolgere i due `{@html …}`.

Run: `cd mobile && npm test 2>&1 | tail -3 && grep -rn "@html" src`
Expected: `5 passed`; ogni `@html` usa `sanitizeHtml(`.

- [ ] **Step 8: Prova manuale**

Con `./restart.sh`, creare una nota via API con un body malevolo e verificare che nella card **non** compaia nessun alert:

```bash
TOKEN=...   # access token preso da DevTools → Network → una richiesta → Authorization
curl -s -X POST http://localhost:8080/api/notes -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"xss","body":"<img src=x onerror=alert(1)><p>ok</p>"}'
```

La card mostra "ok" e nessun popup. Liste di task e tabelle si vedono come prima.

- [ ] **Step 9: Commit**

```bash
git add frontend mobile
git commit -m "fix(security): sanitize note HTML with DOMPurify before {@html}"
```

---

### Task 5.3: Riferimenti alle note senza HTML interpolato

`RichEditor.svelte` costruisce `` `<a href="${href}">${note.title}</a>` ``: un titolo con markup viene interpretato come HTML.

**Files:**
- Modify: `frontend/src/lib/components/RichEditor.svelte:183`
- Modify: `mobile/src/lib/components/RichEditor.svelte:196`

- [ ] **Step 1: Sostituire l'inserimento (web e mobile)**

In entrambi i file, nella funzione `insertNoteRef`, sostituire:

```ts
            editor
                ?.chain()
                .focus()
                .insertContent(`<a href="${href}">${note.title || "(Untitled)"}</a>`)
                .run();
```

con:

```ts
            // Insert a ProseMirror node, not an HTML string: the title is plain text.
            editor
                ?.chain()
                .focus()
                .insertContent({
                    type: "text",
                    text: note.title || "(Untitled)",
                    marks: [{ type: "link", attrs: { href } }],
                })
                .run();
```

Se nel file mobile l'indentazione o la formattazione della chiamata sono diverse, sostituire comunque l'intera espressione `editor?.chain().focus().insertContent(\`<a href=...>\`).run()`.

- [ ] **Step 2: Build e prova manuale**

Run: `cd frontend && npm run build 2>&1 | tail -2 && cd ../mobile && npm run build 2>&1 | tail -2`
Expected: OK.

Manuale: rinominare una nota in `<b>bold</b><img src=x>`, poi inserirne il riferimento in un'altra nota dal picker. Il link mostra il testo letterale `<b>bold</b><img src=x>` e cliccandolo apre la nota.

- [ ] **Step 3: Commit**

```bash
git add frontend/src/lib/components/RichEditor.svelte mobile/src/lib/components/RichEditor.svelte
git commit -m "fix(editor): insert note references as text nodes, not interpolated HTML"
```

---

### Task 5.4: Download autenticato e retry limitato

I link `<a href={attachmentsApi.contentUrl(id)}>` non inviano il Bearer token, quindi danno 401. In più `fetchBlobUrl` e `requestFormData` riprovano all'infinito se il refresh riesce ma la risorsa risponde ancora 401.

**Files:**
- Modify: `frontend/src/lib/api/client.ts`
- Modify: `frontend/src/lib/components/NoteModal.svelte:353`
- Modify: `frontend/src/lib/components/RichEditor.svelte:574`
- Modify: `mobile/src/lib/api/client.ts`

- [ ] **Step 1: Client web**

In `frontend/src/lib/api/client.ts`:

`requestFormData`: aggiungere il parametro `retry = true` e cambiare il blocco 401:

```ts
async function requestFormData<T>(method: string, path: string, formData: FormData, retry = true): Promise<T> {
```

```ts
    if (res.status === 401 && retry) {
        const refreshed = await tryRefresh();
        if (refreshed) return requestFormData<T>(method, path, formData, false);
    }
```

Nell'oggetto `attachments`, **rimuovere** `contentUrl` e sostituire `fetchBlobUrl` con:

```ts
    /**
     * Fetches an attachment with the auth header and returns a blob URL.
     * The caller must URL.revokeObjectURL() it when done.
     */
    async fetchBlobUrl(id: string, retry = true): Promise<string> {
        const headers: Record<string, string> = {};
        if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;
        const res = await fetch(`${BASE}/attachments/${id}/content`, { headers, credentials: 'include' });
        if (res.status === 401 && retry) {
            const refreshed = await tryRefresh();
            if (refreshed) return attachments.fetchBlobUrl(id, false);
        }
        if (!res.ok) throw new Error(`Failed to load attachment: ${res.status}`);
        return URL.createObjectURL(await res.blob());
    },

    /** Downloads an attachment through an authenticated fetch. */
    async download(att: Attachment): Promise<void> {
        const url = await attachments.fetchBlobUrl(att.id);
        const a = document.createElement('a');
        a.href = url;
        a.download = att.original_name;
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 10_000);
    }
```

- [ ] **Step 2: Componenti web**

In `frontend/src/lib/components/NoteModal.svelte:353` sostituire l'`<a href={attachmentsApi.contentUrl(att.id)} …>{att.original_name}</a>` con:

```svelte
<button type="button" class="text-sm hover:underline truncate flex-1 text-left" on:click={() => attachmentsApi.download(att)}>{att.original_name}</button>
```

In `frontend/src/lib/components/RichEditor.svelte:574` sostituire l'`<a href={attachmentsApi.contentUrl(att.id)} …>{att.original_name}</a>` con:

```svelte
<button type="button" class="text-sm font-medium hover:underline truncate block text-left" on:click={() => attachmentsApi.download(att)}>{att.original_name}</button>
```

Controllo: `grep -rn "contentUrl" frontend/src` non restituisce nulla.

- [ ] **Step 3: Client mobile**

In `mobile/src/lib/api/client.ts`:
- applicare a `requestFormData` la stessa modifica `retry = true` / `false` dello Step 1;
- sostituire `fetchBlobUrl` con:

```ts
    async fetchBlobUrl(id: string, retry = true): Promise<string> {
        const base = await getBase();
        const headers: Record<string, string> = { 'X-Client-Type': 'capacitor' };
        if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`;
        const res = await fetch(`${base}/attachments/${id}/content`, { headers });
        if (res.status === 401 && retry) {
            const refreshed = await tryRefresh();
            if (refreshed) return attachments.fetchBlobUrl(id, false);
        }
        if (!res.ok) throw new Error(`Failed to load attachment: ${res.status}`);
        return URL.createObjectURL(await res.blob());
    }
```

- [ ] **Step 4: Build e prova manuale**

Run: `cd frontend && npm run build 2>&1 | tail -2 && cd ../mobile && npm run build 2>&1 | tail -2`
Expected: OK.

Manuale (web): cliccare il nome di un allegato non immagine. Il file si scarica con il nome originale; nel tab Network la richiesta `/content` ha l'header `Authorization` e risponde 200.

- [ ] **Step 5: Commit**

```bash
git add frontend/src mobile/src/lib/api/client.ts
git commit -m "fix(attachments): authenticated downloads; bounded 401 retry"
```

---

### Task 5.5: Refresh token mobile in Keychain/Keystore

`@capacitor/preferences` scrive in SharedPreferences/UserDefaults in chiaro. Il README dice "secure storage", ma non è così.

**Files:**
- Modify: `mobile/package.json`
- Modify: `mobile/src/lib/api/client.ts` (funzioni del refresh token)
- Modify: `README.md`

- [ ] **Step 1: Installare il plugin**

Run: `cd mobile && npm install @aparajita/capacitor-secure-storage@^6 && npx cap sync`

- [ ] **Step 2: Verificare l'API della versione installata**

Run: `grep -n "get(\|set(\|remove(" mobile/node_modules/@aparajita/capacitor-secure-storage/dist/esm/definitions.d.ts`
Expected: firme `get(key: string, ...)`, `set(key: string, data: DataType, ...)`, `remove(key: string, ...)`. Se i nomi sono diversi, adattare lo Step 3.

- [ ] **Step 3: Sostituire le tre funzioni** in `mobile/src/lib/api/client.ts`

Aggiungere l'import:

```ts
import { SecureStorage } from '@aparajita/capacitor-secure-storage';
```

Sostituire `storeRefreshToken`, `getStoredRefreshToken`, `clearStoredRefreshToken` con:

```ts
export async function storeRefreshToken(token: string): Promise<void> {
    await SecureStorage.set(REFRESH_TOKEN_KEY, token);
}

export async function getStoredRefreshToken(): Promise<string | null> {
    const value = await SecureStorage.get(REFRESH_TOKEN_KEY);
    if (typeof value === 'string' && value) return value;

    // One-time migration from the old plaintext Preferences storage.
    const { value: legacy } = await Preferences.get({ key: REFRESH_TOKEN_KEY });
    if (legacy) {
        await SecureStorage.set(REFRESH_TOKEN_KEY, legacy);
        await Preferences.remove({ key: REFRESH_TOKEN_KEY });
        return legacy;
    }
    return null;
}

export async function clearStoredRefreshToken(): Promise<void> {
    await SecureStorage.remove(REFRESH_TOKEN_KEY);
    await Preferences.remove({ key: REFRESH_TOKEN_KEY });
}
```

`Preferences` resta importato: serve ancora per la migrazione e per l'URL del server.

- [ ] **Step 4: Verificare che nessun altro legga il token da Preferences**

Run: `grep -rn "keepcrumb_refresh_token\|REFRESH_TOKEN_KEY" mobile/src`
Expected: occorrenze solo in `mobile/src/lib/api/client.ts`. `mobile/src/lib/stores/auth.ts` usa già `getStoredRefreshToken()`.

- [ ] **Step 5: Build e prova su emulatore**

Run: `cd mobile && npm run build && npx cap sync android`
Manuale: installare la build **precedente**, fare login, poi installare questa sopra senza disinstallare. L'app deve restare loggata (migrazione dal vecchio storage) e, dopo un logout, chiedere di nuovo il login al riavvio.

- [ ] **Step 6: README**

Nella sezione Features, punto **Auth**: sostituire `stored in device secure storage` con `stored in the platform keystore (iOS Keychain / Android Keystore)`.

- [ ] **Step 7: Commit**

```bash
git add mobile/package.json mobile/package-lock.json mobile/src/lib/api/client.ts README.md
git commit -m "fix(mobile): keep refresh token in Keychain/Keystore, migrate from Preferences"
```

---

### Task 5.6: Config Capacitor, URL del server e CSP mobile

**Files:**
- Modify: `mobile/capacitor.config.ts`
- Create: `mobile/src/lib/serverUrl.ts`, `mobile/src/lib/serverUrl.test.ts`
- Modify: `mobile/src/lib/components/ServerSetup.svelte`
- Modify: `mobile/index.html`, `mobile/vite.config.ts`
- Modify: `mobile/package.json` (script di sviluppo)

- [ ] **Step 1: Scrivere il test che fallisce** `mobile/src/lib/serverUrl.test.ts`

```ts
import { describe, expect, it } from 'vitest';
import { validateServerUrl } from './serverUrl';

describe('validateServerUrl', () => {
    it('accepts https', () => {
        expect(validateServerUrl('https://notes.example.com', false)).toBeNull();
    });
    it('accepts http only for localhost unless allowed', () => {
        expect(validateServerUrl('http://localhost:8080', false)).toBeNull();
        expect(validateServerUrl('http://127.0.0.1:8080', false)).toBeNull();
        expect(validateServerUrl('http://192.168.1.10:8080', false)).toMatch(/https/);
        expect(validateServerUrl('http://192.168.1.10:8080', true)).toBeNull();
    });
    it('rejects other schemes and garbage', () => {
        expect(validateServerUrl('ftp://x', true)).not.toBeNull();
        expect(validateServerUrl('javascript:alert(1)', true)).not.toBeNull();
        expect(validateServerUrl('not a url', true)).not.toBeNull();
    });
});
```

- [ ] **Step 2: Eseguire per vederlo fallire**

Run: `cd mobile && npm test 2>&1 | tail -3`
Expected: FAIL `Failed to resolve import "./serverUrl"`.

- [ ] **Step 3: Implementare** `mobile/src/lib/serverUrl.ts`

```ts
// Plain HTTP is allowed only in dev builds (vite dev, or VITE_ALLOW_HTTP=1),
// and always for localhost. Everything else must be HTTPS: tokens and vault
// credentials travel in these requests.
const DEV_ALLOW_HTTP = import.meta.env.DEV || import.meta.env.VITE_ALLOW_HTTP === '1';

export function validateServerUrl(raw: string, allowHttp: boolean = DEV_ALLOW_HTTP): string | null {
    let u: URL;
    try {
        u = new URL(raw.trim());
    } catch {
        return 'Invalid URL';
    }
    if (u.protocol === 'https:') return null;
    if (u.protocol === 'http:' && (allowHttp || u.hostname === 'localhost' || u.hostname === '127.0.0.1')) return null;
    return 'The server address must start with https://';
}
```

Run: `cd mobile && npm test 2>&1 | tail -3`
Expected: tutti i test passano.

- [ ] **Step 4: Usarlo in `ServerSetup.svelte`**

Aggiungere `import { validateServerUrl } from "$lib/serverUrl";`. Nella funzione `save()`, subito **prima** di `await setServerUrl(base);`:

```ts
        const problem = validateServerUrl(base);
        if (problem) {
            error = problem;
            return;
        }
```

Fare lo stesso in `testConnection()`, prima della `fetch`, usando la variabile con l'URL normalizzato di quella funzione (`grep -n "normalizeUrl(" mobile/src/lib/components/ServerSetup.svelte` per trovarla).

- [ ] **Step 5: `mobile/capacitor.config.ts`**

Sostituire il file con:

```ts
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
```

`allowNavigation: ['*']` sparisce: serve per far *navigare* la WebView verso host esterni, non per le `fetch`.

**Effetto collaterale noto:** cambiare l'origin azzera il `localStorage` della WebView (preferenza del tema). URL del server e refresh token sono in storage nativo e restano.

- [ ] **Step 6: Script di sviluppo** (`mobile/package.json`)

Aggiungere:

```json
        "cap:run:android:dev": "VITE_ALLOW_HTTP=1 npm run build && CAP_DEV=1 npx cap sync android && CAP_DEV=1 npx cap run android",
```

- [ ] **Step 7: CSP mobile**

In `mobile/index.html`, dentro `<head>` dopo il meta `viewport`:

```html
    <meta http-equiv="Content-Security-Policy" content="default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob:; font-src 'self' data:; connect-src %CSP_CONNECT%; object-src 'none'; base-uri 'self'; form-action 'none'">
```

In `mobile/vite.config.ts`, dentro l'array `plugins`, dopo `svelte({...})`:

```ts
        {
            // The backend URL is chosen at runtime, so connect-src cannot list it.
            // HTTPS everywhere in release builds; plain HTTP only in dev builds.
            name: 'csp-connect-src',
            transformIndexHtml(html: string, ctx: { server?: unknown }) {
                const allowHttp = ctx.server !== undefined || process.env.VITE_ALLOW_HTTP === '1';
                return html.replace('%CSP_CONNECT%', allowHttp ? "'self' https: http: ws:" : "'self' https: http://localhost:* http://127.0.0.1:*");
            }
        }
```

- [ ] **Step 8: Build e prova su emulatore**

Run: `cd mobile && npm run build && grep -o "connect-src[^;]*" dist/index.html`
Expected: `connect-src 'self' https: http://localhost:* http://127.0.0.1:*`.

Manuale: `npm run cap:run:android:dev`, configurare il server di sviluppo (`http://10.0.2.2:8080` sull'emulatore) e fare login. Nessun errore CSP in `chrome://inspect` → console. Su una build di release, un URL `http://192.168…` viene rifiutato da ServerSetup.

- [ ] **Step 9: Commit**

```bash
git add mobile
git commit -m "fix(mobile): https WebView origin, require https server URL, add CSP"
```

---

### Task 5.7: CSP per il frontend web

**Files:**
- Modify: `frontend/svelte.config.js`

- [ ] **Step 1: Aggiungere la CSP**

Sostituire `frontend/svelte.config.js` con:

```js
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
```

- [ ] **Step 2: Verifica**

Run: `cd frontend && npm run build 2>&1 | tail -2`
Expected: OK.

Manuale (`./restart.sh`): aprire l'app con DevTools → Console aperta. Scorrere login, lista, apertura di una nota, editor (emoji picker, tabelle), anteprima di immagini, audio, cambio tema. **Nessun** messaggio `Refused to … because it violates the Content Security Policy`. Se una funzione viene bloccata, aggiungere la sola sorgente necessaria alla direttiva relativa e annotare il motivo in un commento.

- [ ] **Step 3: Commit**

```bash
git add frontend/svelte.config.js
git commit -m "feat(web): Content-Security-Policy"
```

---

### Task 5.8: Testi onesti sulla cifratura

`frontend/src/lib/components/NoteModal.svelte:516` dice "The note body will be encrypted end-to-end": è falso, la cifratura avviene sul server. Gli allegati delle note segrete non sono cifrati affatto.

**Files:**
- Modify: `frontend/src/lib/components/NoteModal.svelte`
- Modify: `mobile/src/lib/components/NoteModal.svelte`

- [ ] **Step 1: Web**

In `frontend/src/lib/components/NoteModal.svelte`, sostituire il testo:

```
The note body will be encrypted end-to-end. You'll need this credential to unlock it later.
```

con:

```
The note body will be encrypted on the server with your vault key. Attachments are not encrypted.
```

- [ ] **Step 2: Mobile**

Run: `grep -n "encrypted" mobile/src/lib/components/NoteModal.svelte`
Sostituire ogni frase che parla di cifratura "end-to-end" o che non cita gli allegati con lo stesso testo dello Step 1. Se nel componente mobile non c'è un testo esplicativo, aggiungerne uno sotto l'input della credenziale, con la classe dei testi d'aiuto vicini.

- [ ] **Step 3: Build**

Run: `cd frontend && npm run build 2>&1 | tail -2 && cd ../mobile && npm run build 2>&1 | tail -2`
Expected: OK.

- [ ] **Step 4: Commit**

```bash
git add frontend/src mobile/src
git commit -m "fix(ui): accurate encryption wording; warn that attachments are not encrypted"
```

---

## Verifica di fine fase

- [ ] `cd frontend && npm audit --omit=dev && npm test && npm run build` e lo stesso in `mobile/`: tutto verde, 0 vulnerabilità.
- [ ] `grep -rn "@html" frontend/src mobile/src | grep -v sanitizeHtml`: nessun risultato.
- [ ] `grep -rn "allowNavigation\|androidScheme: 'http'" mobile/`: nessun risultato.
- [ ] Giro completo su web ed emulatore Android: login, note normali e segrete, allegati (anteprima, audio con seek, download), riferimenti tra note, logout.
