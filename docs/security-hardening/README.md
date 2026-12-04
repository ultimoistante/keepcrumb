# Keepcrumb — Piano di hardening e ottimizzazione

> **Per chi esegue con agenti:** SUB-SKILL RICHIESTA: usare superpowers:subagent-driven-development (consigliato) o superpowers:executing-plans per eseguire ogni fase task per task. Gli step usano checkbox (`- [ ]`) per il tracciamento.

**Obiettivo:** chiudere le falle di sicurezza emerse dall'audit del 2026-12-04, correggere i bug collegati e applicare le ottimizzazioni a basso rischio, senza riscrivere l'applicazione.

**Architettura:** backend Go (chi + sqlx + SQLite) con router estratto in un package `server` testabile, migrazioni versionate con `PRAGMA user_version`, nuovo package `vault` (envelope encryption DEK/KEK con pepper lato server). Frontend SvelteKit e mobile Capacitor ricevono sanitizzazione HTML, CSP, storage sicuro e adeguamenti alle nuove API.

**Tech stack:** Go 1.25, chi v5, sqlx, mattn/go-sqlite3, golang.org/x/crypto (argon2, bcrypt), SvelteKit 2 / Svelte 4, Capacitor 6, TipTap 2, DOMPurify, Vitest.

---

## Fasi

Ogni fase produce software funzionante e testato, e si può rilasciare da sola. L'ordine conta: le fasi successive usano l'infrastruttura di test e le migrazioni create nella Fase 1.

| # | File | Contenuto | Falle coperte |
|---|------|-----------|---------------|
| 1 | [fase-1-fondamenta-backend.md](fase-1-fondamenta-backend.md) | Harness di test, migrazioni versionate, segreto JWT obbligatorio, proxy fidati, CORS esatto, cookie `Secure`, timeout HTTP, graceful shutdown, header | Critica 1, 3 · Alta 7, 8, 12 (slowloris) |
| 2 | [fase-2-sessioni-auth.md](fase-2-sessioni-auth.md) | Timing del login, rotazione atomica dei refresh token, logout che revoca davvero, revoca al cambio password, pulizia token scaduti, token di setup, protezione dell'ultimo admin | Alta 10, 13 · Medie (timing, admin) |
| 3 | [fase-3-vault-v2.md](fase-3-vault-v2.md) | Vault con DEK unica cifrata per credenziale, pepper lato server, blocco dopo tentativi falliti, limite di concorrenza su Argon2, migrazione dei vault legacy, adeguamento di web e mobile | Critica 2, 4 · Alta 12 (Argon2 DoS) |
| 4 | [fase-4-allegati-dati.md](fase-4-allegati-dati.md) | Upload in streaming, `ServeContent` con Range, `Content-Disposition` sicuro, allowlist MIME, pulizia dei file orfani, controllo di proprietà dei tag, validazione degli input | Alta 12 (multipart) · Medie (allegati, tag, input) |
| 5 | [fase-5-frontend-mobile.md](fase-5-frontend-mobile.md) | `npm audit fix`, DOMPurify, escape del titolo nei riferimenti, download autenticato, secure storage su mobile, config Capacitor, CSP, avviso sugli allegati delle note segrete | Critica 5, 6 · Alta 9, 11 · bug download |
| 6 | [fase-6-ottimizzazioni.md](fase-6-ottimizzazioni.md) | Pool SQLite con letture concorrenti, indici, query della lista senza `GROUP BY` | Ottimizzazioni |

## Stato (2026-12-04)

Fasi 1–6 eseguite (branch `hardening/fase-1` … `fase-6`, poi `fix/post-hardening`, in catena).

Correzioni aggiunte durante l'esecuzione:
- password di login oltre 72 byte rifiutata con 422 (limite di bcrypt);
- ultimo admin protetto in transazione, anche in cancellazione;
- l'aggiornamento di soli metadati non riscrive il body cifrato (evitava di annullare una migrazione del vault concorrente);
- togliendo il flag segreto si conserva la modifica inviata (un body vuoto viene ignorato);
- l'auto-save non salva in chiaro il body di una nota marcata segreta;
- mobile: registrazione e cambio server riparati; cambiando server la sessione viene scartata;
- errori di `svelte-check` azzerati.

Follow-up aperti:
- `npm audit` sulle sole dipendenze di sviluppo segnala ancora vulnerabilità che richiedono cambi di major (Vite, SvelteKit, Vitest, Svelte); quelle di produzione sono a 0;
- prove manuali su emulatore/dispositivo Android e iOS non eseguite;
- upgrade del vault legacy da provare con le credenziali reali, su una copia del DB.

## Decisioni di progetto

1. **Vault v2 (envelope encryption).** Una chiave dati casuale (DEK, 32 byte) cifra i body delle note segrete. La DEK è salvata due volte, cifrata con una KEK per ogni credenziale (PIN e/o password). KEK = `HMAC-SHA256(VAULT_PEPPER, Argon2id(credenziale, salt))`.
   - Cambiare o aggiungere una credenziale non richiede di ricifrare le note.
   - PIN e password aprono le stesse note (oggi non è così).
   - Gli hash bcrypt della credenziale vault spariscono: la verifica avviene sbloccando la DEK (AES-GCM autenticato).
   - Chi ruba solo il DB non può fare brute force offline del PIN, perché serve anche `VAULT_PEPPER`, che vive nell'ambiente del server.
   - **Rischio accettato:** perdere `VAULT_PEPPER` significa perdere tutte le note segrete. Va documentato nel README principale e incluso nei backup.
2. **Niente E2E.** La cifratura resta lato server: il server vede il plaintext durante lo sblocco. È fuori scopo; va scritto chiaramente nel README.
3. **Codici di stato del vault.** Una credenziale vault sbagliata restituisce **403**, non 401. Il client fa auto-refresh e retry su 401, e ogni tentativo sbagliato verrebbe contato due volte dal blocco.
4. **Blocco del vault.** È per utente, salvato in DB. Dopo 5 errori consecutivi scatta un blocco di 1 minuto, che raddoppia a ogni errore successivo fino a un massimo di 24 ore. Un mutex per utente serializza i tentativi, così le richieste parallele non aggirano il contatore.
5. **Proxy fidati.** `X-Forwarded-For` è considerato solo se il peer diretto è in `TRUSTED_PROXIES` (CIDR). Il default è vuoto: nessun header viene creduto.
6. **Sanitizzazione HTML lato client** (DOMPurify) e non lato server. Le note non sono condivise tra utenti e TipTap produce attributi `data-*` che una policy server-side generica tende a rompere.

## Fuori scopo (follow-up separati)

- Cifratura degli allegati delle note segrete: richiede la credenziale anche in download. Per ora c'è solo un avviso in UI (Fase 5).
- Package condiviso tra `frontend/` e `mobile/` per eliminare la duplicazione di client API, store e componenti.
- Paginazione della lista note: oggi la ricerca è lato client su tutte le note. Prima serve una ricerca server-side.
- Rilevamento del riuso dei refresh token (revoca della famiglia di token).
- Cambio della password di login da parte dell'utente (l'endpoint non esiste).
- Script di sviluppo (`run.sh`, `stop.sh`, `reset.sh`): log in `/tmp` e `pkill -f` con pattern ampi. Riguardano solo lo sviluppo locale.

## Convenzioni per l'esecuzione

- **Test backend:** `cd backend && go test ./...`. Dalla Fase 1 esiste `backend/internal/testenv` con un server `httptest` completo su un DB temporaneo.
- **Test frontend e mobile** (dalla Fase 5): `npm test` in `frontend/` e in `mobile/` (Vitest).
- **Build:** `cd backend && CGO_CFLAGS="-Wno-discarded-qualifiers" go build -o keepcrumb-backend .`; `cd frontend && npm run build`; `cd mobile && npm run build`.
- **Commit** frequenti, uno per task, con messaggi Conventional Commits.
- **Branch:** lavorare su un branch per fase (`hardening/fase-1`, …), non su `main`.
- **Variabili d'ambiente nuove** (riepilogo):

| Variabile | Fase | Obbligatoria | Default | Note |
|-----------|------|--------------|---------|------|
| `JWT_SECRET` | 1 | sì | — | ≥ 32 caratteri. `openssl rand -base64 48` |
| `TRUSTED_PROXIES` | 1 | no | vuoto | CIDR separati da virgola, es. `127.0.0.1/32,::1/128` |
| `COOKIE_SECURE` | 1 | no | `true` | `false` solo in sviluppo su HTTP |
| `AUTH_RATE_LIMIT_PER_MIN` | 1 | no | `20` | |
| `API_RATE_LIMIT_PER_MIN` | 1 | no | `200` | |
| `SETUP_TOKEN` | 2 | no | generato e stampato nel log | Serve solo al primo avvio |
| `VAULT_PEPPER` | 3 | sì | — | ≥ 32 caratteri. **Fare backup: se si perde, si perdono le note segrete** |
| `MAX_UPLOAD_MB` | 4 | no | `50` | |
| `JWT_REFRESH_SECRET` | 1 | — | — | **Rimossa**: non era usata |
