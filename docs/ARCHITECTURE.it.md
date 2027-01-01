🌐 [English](ARCHITECTURE.md) | **Italiano**

# Architettura

> Design attuale: cosa è costruito e perché, aggiornato man mano che le funzionalità arrivano (sezioni marcate *implementato* / *aggiornato*). È nato come design del Giorno 1; il registro datato dei cambiamenti è in [EVOLUTION.it.md](EVOLUTION.it.md), il modello esatto del pacing in [PACING.it.md](PACING.it.md), il contratto del core in [CORE-CLI.it.md](CORE-CLI.it.md).
> Si basa sui vincoli reali emersi in `RESEARCH.md` (v3): Claude espone soprattutto **percentuali di utilizzo** su finestre multiple e concorrenti (5 ore + settimanale), non un pool di token con un unico totale; Copilot espone invece contatori discreti (premium requests / crediti) su un ciclo di fatturazione mensile.

---

## 0. Una decisione di design che precede tutto il resto

Il concept originale in `CLAUDE.md` (`{ used, total, resetDate }`) assume **un solo contatore per servizio**. La ricerca mostra che non basta:

- **Claude**: 2-3 finestre di quota concorrenti e indipendenti — `five_hour` (rolling 5h), `seven_day` (rolling 7gg, tutti i modelli), `seven_day_opus` (rolling 7gg, solo Opus). Ognuna ha una propria `utilization` (%) e un proprio `resets_at`. Non c'è un "totale token mensile" da leggere dall'account: il rinnovo mensile esiste solo come **data di fatturazione dell'abbonamento**, scollegata dalle finestre di utilizzo.
- **Codex (ChatGPT)**: percentuali su finestre rolling di 5 ore e 7 giorni, lette dal core Go da `codex app-server` (#148) e riconosciute da `windowDurationMins`, mai dalla posizione primary/secondary.
- **Copilot**: un contatore discreto (`premium_requests` + `ai_credit`) legato al ciclo di fatturazione mensile — qui il modello "used/total/resetDate" originale funziona bene così com'è.
- **GLM (GLM Coding Plan di z.ai)**: crediti su una finestra di 5 ore (si azzera 5 ore dopo il primo uso) e una settimanale (ogni 7 giorni dall'abbonamento), letti dal core Go dall'endpoint di utilizzo di z.ai con la chiave API del piano (#390, approccio e fonti su #389). Ogni voce dà usato, totale e reset: due finestre `count` di durata fissa, entrambe con il totale, nessuna finestra di ciclo di fatturazione (il piano rinnova alla data dell'abbonamento, che l'endpoint non restituisce).
- **Mistral**: percentuali su un ciclo di fatturazione mensile per quota — `api_budget` e `vibe_budget` (separate su Pro, un unico budget unito quando `merged=true`), più finestre interne settimanali/5 ore, lette dal core Go dall'API pubblica di fatturazione con la chiave API del piano (#525, approccio e fonti su #522).

**Proposta:** generalizzare l'interfaccia dei service da un singolo contatore a una **lista di "finestre di quota"** (`quotaWindows`) per account, ciascuna con il proprio tipo di periodo (`rolling-hours`, `rolling-days`, `billing-cycle`) e la propria unità di misura (`percentage` per Claude, Codex e Mistral, `count` per Copilot e GLM). L'indicatore "Token/gg" richiesto va quindi ridefinito come **"% di quota consumata per giorno lavorativo"** per Claude, "richieste premium consumate/giorno lavorativo" per Copilot e "crediti usati per giorno lavorativo" per GLM — normalizzando comunque tutto a una percentuale per il confronto visivo nel widget quando serve mostrare un unico numero aggregato.

Questo va confermato esplicitamente perché cambia l'interfaccia `fetchUsage()` già scritta in `CLAUDE.md`:

```js
// Proposta di interfaccia estesa (sostituisce { used, total, resetDate, dailyHistory })
{
  planTier: string,
  subscriptionRenewsAt: Date | null,        // data di fatturazione, se nota
  quotaWindows: Array<{
    id: string,                              // 'five_hour' | 'seven_day' | 'seven_day_opus' | 'ai_credits' | ...
    label: string,
    periodType: 'rolling-hours' | 'rolling-days' | 'billing-cycle',
    periodLength: number | null,             // ore, giorni o mesi secondo periodType (5, 7, 1); null = ignota, niente pacing
    unit: 'percentage' | 'count',
    used: number,                            // 0-100 se percentage, valore assoluto se count
    total: number | null,                    // null se il servizio non espone un totale (caso Claude)
    resetsAt: Date,
  }>,
  offers: Array<{ label: string, factor: number, upTo: boolean, windows: string[],
                  startsAt: Date | null, endsAt: Date | null, source: 'provider' | 'manual' }>,  // #545, omitted when empty
  dailyHistory: Array<{ date: string, perWindow: Record<string, number> }>,
}
```

Se preferisci restare più semplici e trattare solo la finestra più rilevante per servizio (es. solo `seven_day` per Claude, ignorando 5h e Opus), possiamo farlo come opzione di scope ridotto — ma perderesti la vista "sto per sforare la finestra delle 5 ore proprio oggi", che è probabilmente l'informazione più operativa per non restare bloccati a metà giornata.

---

## 1. Impostazioni (settings) — schema dati

Estende `store/index.ts` (default in `store/defaults.ts`, normalizzazione del file su disco in `store/normalize.ts`). Lo store di Electron è un file JSON in chiaro, solo per il proprietario, `aipermiler-config.json` in userData (`store/fileStore.ts`, #463; fino ad allora lo cifrava electron-store, con una chiave scritta nel repository). Non contiene segreti dei provider: il token Copilot e le chiavi API GLM e Mistral stanno nel keyring dell'OS, gestiti dal core Go (#179, #390, #525), e Codex non salva nulla di segreto (#178). I segreti non arrivano mai al renderer.

**Dove stanno le impostazioni (#337):** gli account, l'intervallo di aggiornamento, la soglia di avviso e la conservazione dello storico appartengono al servizio del core, unico scrittore del suo `store.json`; la finestra Impostazioni li legge e li salva attraverso di lui (docs/CORE-CLI.it.md, "Impostazioni attraverso il servizio") e li mostra in sola lettura quando il servizio non è in esecuzione. La sua sezione Servizio (#372) installa, avvia, ferma e disinstalla il servizio per utente del core e ne accende o spegne l'avvio all'accesso, tramite i comandi `service` del core incluso (`main/serviceControl.ts`; la logica per sistema operativo sta nel core, #371); dopo un avvio gli account diventano modificabili senza riaprire le Impostazioni. All'avvio l'AppImage, che non può installare il servizio, avvia il core incluso quando nessun servizio è in esecuzione (`appImageAutoStart`, #490); gli altri pacchetti non avviano nulla. Un core avviato dall'AppImage gira dal suo mount temporaneo, quindi l'app lo ferma prima di chiudersi (`createQuitStopper`): altrimenti va in crash (SIGBUS) appena il mount sparisce. Lo store di Electron tiene solo ciò che è suo: `ui` (aspetto, finestra, badge del tray), `updates`, `diagnostics`, il `clientId` della OAuth App Copilot e l'utente collegato, più una copia degli account e di quelle impostazioni per il widget e i suoi timer finché non leggono il servizio (#341).

**Rename in AIpermiler (v0.5.0, #200):** l'app si chiamava IA Hypermiler fino alla v0.4.18, con lo store in `<appData>/ia-hypermiler` e il token Copilot nel servizio del keyring `hypermiler`. La v0.5.0 è stata la release ponte che ha spostato entrambi (e sostituito la vecchia app negli installer); le migrazioni sono state rimosse nella v0.6.0 (#204). Un'installazione v0.4.x deve passare prima dalla v0.5.0: dalla v0.6.0 in poi la vecchia cartella e il vecchio servizio del keyring non vengono più letti e la vecchia app non viene più sostituita. Il GUID NSIS resta fissato su quello del vecchio appId, perché cambiarlo installerebbe l'app in parallelo a una già aggiornata.

**Copilot:** letto tramite la CLI del core Go da #179 (`aipermiler-core usage copilot --account <id> --host … --scope …`). Il collegamento passa dal servizio sempre attivo del core da #338 (`main/serviceCopilot.ts`, docs/CORE-CLI.it.md "Azioni sull'account Copilot"): un PAT va a `PUT /api/v1/accounts/{id}/token` (il servizio lo passa a `token set` su stdin), l'accesso con OAuth App è `POST /api/v1/accounts/{id}/login` (loopback PKCE nel core; l'app apre solo l'URL di autorizzazione annunciato dal servizio, verificato rispetto all'host dell'account, poi interroga `GET …/login` fino al nome utente o a un errore; le Impostazioni possono annullarlo, `DELETE …/login`). Il core tiene il token nel keyring dell'OS; disconnessione e rimozione chiamano `DELETE …/token`. Senza servizio in esecuzione queste azioni sono disattivate nelle Impostazioni con un messaggio (decisione D1 del proprietario su #181: nessun ripiego sulla CLI). `main.ts moveCopilotTokensToKeyring` consegna una volta il token salvato da una versione precedente, poi lo cancella dallo store.

**Codex:** letto tramite la CLI del core Go da #178: `main/providers.ts` interroga `main/core.ts` (`aipermiler-core usage codex [--codex-bin <percorso>]`, contratto in [CORE-CLI](CORE-CLI.it.md)), e il core esegue `codex app-server` con l'accesso a Codex dell'utente. Niente finestra di login, cookie di partition o token nell'app. Senza accesso arriva il codice `signed_out`, mostrato come indicazione per accedere (`error.codexSignedOut`). La `partition` dell'account resta solo perché i cookie chatgpt.com della vecchia route di login (#82) vengano cancellati una volta all'avvio.
**GLM:** letto tramite la CLI del core Go da #390 (`aipermiler-core usage glm --account <id>`, contratto in [CORE-CLI](CORE-CLI.it.md)): una `GET api.z.ai/api/monitor/usage/quota/limit` con la chiave API del piano dal keyring dell'OS (`glm/<id>`), finestre riconosciute per `(type, unit, number)` — `CREDIT_LIMIT (3, 5)` → `glm-5h`, `(6, 1)` → `glm-7d` — ed errori di z.ai letti dal corpo (risponde HTTP 200 con `success`/`code`): 401 → `signed_out` / `token_rejected`, 1001 → `signed_out` / `not_connected`, keyring non raggiungibile → `unavailable` / `keyring_unavailable`. Il collegamento passa dal servizio sempre attivo del core da #391 (`accounts:connectGlm` → `PUT /api/v1/accounts/{id}/token`, la chiave nel corpo della richiesta, `token set` su stdin dopo una prima lettura della quota; le stesse azioni token di Copilot in `main/serviceCopilot.ts`, senza login e senza host: la chiave va solo ad `api.z.ai`): il livello del piano risposto da z.ai torna come `username` ed Electron lo tiene come `planLevel`, il segno di un account collegato, l'unico campo dell'account che Electron conserva per sé. Scollegamento e rimozione chiamano `DELETE …/token`. Nessun giorno di rinnovo da inserire: ogni finestra comunica il suo reset.

**Mistral:** letto tramite la CLI del core Go da #525 (`aipermiler-core usage mistral --account <id>`, contratto in [CORE-CLI](CORE-CLI.it.md)): `GET api.mistral.ai/v1/billing/subscription` e `/v1/billing/budget` con la chiave API dal keyring dell'OS (`mistral/<id>`), un'unica scadenza condivisa di 10 s, nessun redirect seguito. Finestre: `api_budget` → `mistral-api-month`, `vibe_budget` → `mistral-vibe-month`, un solo `mistral-merged-month` quando `merged=true`; finestre interne `week`/`5h` con varianti `-member-`; `included=false` e finestre interne con reset nullo non emettono nulla. Il collegamento passa dal servizio sempre attivo del core da #523 (`accounts:connectMistral` → `PUT /api/v1/accounts/{id}/token`, la chiave nel corpo della richiesta, `token set` su stdin dopo le letture di fatturazione; le stesse azioni token di Copilot e GLM in `main/serviceCopilot.ts`, senza login e senza host: la chiave va solo ad `api.mistral.ai`): il nome del piano risposto da Mistral torna come `username` ed Electron lo tiene come `planTier`, il segno di un account collegato. Scollegamento e rimozione chiamano `DELETE …/token`. Nessun giorno di rinnovo da inserire: ogni finestra emessa comunica il suo reset.

```js
{
  // Registro di N account indipendenti dal provider (issue #4, EVOLUTION.md punto 3):
  // parte comune + parte specifica, unione discriminata su `provider`. Fino a v0.1.2 erano
  // due slot fissi { claude, copilot }: convertiti una volta all'avvio da store/migrate.ts,
  // mantenendo gli id 'claude'/'copilot' (così history.* resta valido senza riscritture).
  // La parte specifica per provider lato main vive in main/providers.ts.
  accounts: Array<{
    // --- comune ---
    id: string,                // 'claude'/'copilot' se migrato, altrimenti '<provider>-<uuid8>'
    provider: 'claude' | 'copilot' | 'codex' | 'glm',
    label: string,             // nome mostrato in tabella e nelle tab del widget ("Claude", "Claude 2"…)
    enabled: boolean,
    subscription: {
      renewalRule: { type: 'dayOfMonth', day: number } | { type: 'rrule', rrule: string },
    },
    workSchedule: {  // per account dalla 0.4.6 (prima era un'impostazione globale, ereditata da ogni account all'aggiornamento)
      enabled: boolean, // se false, ogni giorno vale come giornata piena (pacing non legato a giorni/ore specifici — es. account personale)
      days: {
        mon: 'full' | 'half' | 'off',
        tue: 'full' | 'half' | 'off',
        wed: 'full' | 'half' | 'off',
        thu: 'full' | 'half' | 'off',
        fri: 'full' | 'half' | 'off',
        sat: 'full' | 'half' | 'off',
        sun: 'full' | 'half' | 'off',
      },
      hoursPerDay: number, // un solo numero, non un intervallo inizio/fine (feedback utente, Giorno 2):
                           // l'arco lavorato si legge dai campioni del giorno, dal primo all'ultimo
                           // aumento (pacing/pace.TodayActivity, anticipato dalla prima sessione
                           // Claude Code locale di oggi); parte di oggi trascorsa = arco /
                           // hoursPerDay (pacing/pace.TodayActivity, almeno 2h).
    },
  } & (
    { // --- provider: 'claude' ---
      authMethod: 'password' | 'google' | 'sso',
      session: {
        sessionKey: string,        // cifrato; sempre null da #140
        organizationId: string | null, // risolto automaticamente al login (GET /api/organizations)
        capturedAt: string,        // ISO date
        expiresAt: string | null,  // stimata ~30gg, da ri-validare
      },
      partition: string,         // 'persist:account-<id>': cookie claude.ai isolati per account,
                                 // cancellati da Disconnetti/Rimuovi e prima di ogni login (issue #4)
      localInsights: boolean,    // sessioni Claude Code locali attribuite a questo account (max 1)
    } | { // --- provider: 'codex' ---
      partition: string,         // persist:account-<id>, conteneva i vecchi cookie chatgpt.com (cancellati una volta, #178)
      binaryPath: string | null, // percorso assoluto di codex, o null: lo trova il core
    } | { // --- provider: 'copilot' ---
      authMethod: 'pat' | 'oauth',  // sceglie quale pannello di connessione mostrare; aggiornato dall'ultima connessione riuscita
      accountScope: 'personal' | 'organization', // sceglie gli endpoint letti (piano personale o seat aziendale)
      credentials: { token: string | null, username: string | null },  // token: null da #179 (sta nel keyring dell'OS del core,
                                 // voce copilot/<id>); qui attende solo un token di una versione precedente finché non viene spostato
      oauthApp: { clientId: string | null },  // non è un segreto; il client secret non viene mai persistito
      manualQuota: number, // l'API di billing non espone il totale del piano: valore inserito dall'utente
      experimentalWarningAcknowledged: boolean,
    } | { // --- provider: 'glm' ---
      planLevel: string | null,  // il piano indicato da z.ai alla verifica della chiave ("lite"), il segno di un
                                 // account collegato (#391); la chiave API sta nel keyring dell'OS del core (glm/<id>, #390)
    }
  )>,


  ui: {
    language: 'auto' | 'en' | 'it',       // 'auto' segue la lingua del sistema (vedi §4c)
    windowStyle: 'filled' | 'filled-dark' | 'transparent-digital',
    alwaysOnTop: boolean,
    animations: boolean,                 // default true; reduced motion ha la precedenza
    accentColor: string,
    bounds: { x, y, width, height },       // posizione/dimensione persistita
    chartRange: 'week' | 'month',
    notifications: 'off' | 'excess' | 'all', // notifiche sul ritmo (HYP#68), impostazione del core; ha sostituito notificationThresholdPercent
  },

  history: {
    // Scritto da Electron fino a #341; da allora lo storico lo tiene il servizio del core
    // (store.json); solo la pulizia una tantum di #140 tocca ancora questi campi.
    // append-only, un record per giorno per finestra di quota; retention configurabile (default 90gg) per non far crescere il file all'infinito
    dailyUsage: Array<{ date: string, accountId: string, windowId: string, used: number }>,
    lastGood: Record<accountId, RawAccountUsage>, // ultimo dato riuscito per account (fallback)
  },

  advisorCache: { generatedAt: string, adviceText: string },

  meta: {
    notifiedToday: Record<string, boolean>, // flag anti-doppia-notifica per account/giorno
    claudeCookiesMigrated?: boolean,         // copia una tantum dei cookie da defaultSession alla partition del Claude migrato
  },
}
```

Sezioni del pannello impostazioni (finestra separata `renderer/settings.html`, aperta dal tray o da un'icona ingranaggio nel widget):

1. **Account e sessioni** — *(aggiornato, issue #4)* una **tabella** di account (Nome | Provider | Stato | Attivo | azioni Configura/Connetti/Disconnetti/Rimuovi) con "Aggiungi account"; "Configura" apre sotto la riga il pannello del provider (campi comuni + specifici). Descrizione originale: per Claude e Copilot: stato connessione, metodo (password/SSO/PAT/OAuth device), pulsante "Connetti/Riconnetti" che apre una `BrowserWindow` di login per Claude o il device-flow per Copilot, data di scadenza sessione stimata, toggle "seat aziendale" con avviso automatico se attivo su Copilot ("funzionalità sperimentale, può interrompersi senza preavviso").
2. **Rinnovo** — giorno di rinnovo abbonamento *(tipo piano e ambito dell'account Claude rimossi a 2026-10: inseriti a mano e non usati da nessun calcolo; gli account si distinguono dal nome)* (selettore semplice "giorno del mese"; dietro le quinte salvato come RRULE minimale `FREQ=MONTHLY;BYMONTHDAY=n` così in futuro si possono aggiungere ricorrenze diverse senza cambiare schema). *(Da 2026-10:)* il giorno manuale è solo un ripiego — la fine periodo di una finestra è il suo `resetsAt`, poi il `subscriptionRenewsAt` del provider (Copilot `quota_reset_date`; il report di fatturazione riparte per definizione il 1° del mese UTC successivo), poi il giorno manuale. Le Impostazioni bloccano il campo e mostrano la data del provider quando ogni finestra con pacing ne ha una (`renderer/renewal.ts`); oggi serve solo per il limite di spesa Claude aziendale.
3. **Calendario di lavoro** — *(per account dalla 0.4.6: ultima sezione del dettaglio di ogni account, compressa con un riassunto di una riga)* 7 selettori giorno con 3 stati (pieno/mezza/riposo), un interruttore "attivo" (spento = ogni giorno conta come giornata piena, es. account personale; spento su un account nuovo dalla 0.7.1, #440) e ore/giorno (riservato). Usato per calcolare budget e proiezioni su "giorni lavorativi rimanenti", non su giorni di calendario.
4. **Aspetto** — lingua (Automatica / English / Italiano), stile finestra (le tre skin descritte sotto), always-on-top, colore accento, intervallo grafico (settimana/mese) di default.
5. **Notifiche** — soglia percentuale di allarme (default 80%, come da `CLAUDE.md`, ma ora configurabile), eventualmente per-finestra (es. avviso separato per il limite 5h di Claude). *(Aggiornato, HYP#68:)* sostituita dalle notifiche di ritmo Off / Solo eccesso / Tutte, un'impostazione del core (docs/PACING.it.md §3.17). *(HYP#513:)* ogni notifica di ritmo mostrata aggiunge una riga JSON a `pace-notices.jsonl` nella cartella dati dell'app (`main/noticeLog.ts`): `at`, `kind` (`overuse`, `underuse`, `almostOut`, `today`), `accountId`, `windowId` e, per l'eccesso, `step`. Dice quali avvisi l'utente ha visto, per tarare le costanti del ritmo (#28); nessuna etichetta, solo su questo computer; le righe più vecchie della conservazione dello storico spariscono con la notifica successiva. Nell'app non la legge nulla.
6. **Avanzate** — placeholder per le evoluzioni future (vedi §5): abilitazione futura server locale, export dati.

---

## 2. Finestra principale — le tre "skin"

Tutte leggono dagli stessi dati (IPC dal main, nessuna duplicazione di logica) e cambiano solo `renderer/style.css` + flag di creazione della `BrowserWindow`.

**Stile "pieno" (classico - light):**
sfondo opaco, layout a blocchi con bordi. *(Aggiornato:)* sempre `frame: false` con la titlebar custom dell'app, che compare in hover — con `frame: true` la titlebar nativa del sistema operativo compariva sopra quella custom (feedback utente).

**Stile "pieno" (dark):** *(aggiunta, feedback utente)*
Stessa struttura opaca/non trasparente della skin classica, con colori invertiti (sfondo scuro, testo chiaro) — vedi i token `--*-filled-dark` in `renderer/style.css`. Nessuna differenza di comportamento rispetto alla skin classica oltre ai colori (stessa titlebar custom, stesso comportamento hover, stesso layout).

**Stile "trasparente/digitale":**
`frame: false`, `transparent: true`, `titleBarStyle` nascosto. Numeri/barre in stile HUD (font monospazio, glow statico leggero). Pulsanti di sistema (chiudi/riduci) ricreati come controlli custom in overlay, `opacity: 0` di default e `opacity: 1` solo on-hover via CSS, con `-webkit-app-region: drag` sull'area libera per permettere lo spostamento finestra senza barra del titolo nativa.

**Animazioni di stato opzionali (#119, #66, #121):** le animazioni sono ammesse ma devono essere disattivabili, sobrie, comunicare uno stato e fermarsi con `prefers-reduced-motion`. Impostazioni → Aspetto → **Animazioni della finestra** (`ui.animations`, default `true`, normalizzato anche per gli store esistenti) controlla gli effetti nel solo renderer, senza dipendenze:

- Se una finestra di quota dell'account visualizzato è a rischio o esaurita, i valori mostrati in rosso (`.severity-warning` e il verdetto a rischio/esaurito delle righe delle finestre) hanno un glow rosso statico con `text-shadow`, disegnato una volta (#125; ha sostituito un bordo attorno a tutta la finestra, che non diceva quale valore fosse a rischio). Dove le righe delle finestre sono nascoste, l'allarme passa all'etichetta sotto il valore (rossa, con un pallino), così una finestra a rischio sotto la soglia di colore non resta muta: in vista compatta il nome dell'account, nella vista completa di un account con una sola finestra l'intera etichetta. Un timer fa lampeggiare quei valori ogni 10 s per 1,5 s (tonalità quasi bianca con glow rosso, poi più scura, tre volte), senza animazioni fra un lampeggio e l'altro. Si anima solo `opacity` (#447): ogni valore ha una copia `::after` del suo testo nel colore del lampeggio con il suo glow statico (`data-pulse-text`, scritto dal renderer a ogni lampeggio e dopo ogni render durante uno, testo alternativo vuoto per gli screen reader); i due strati sono disegnati una volta, la copia compare nei battiti chiari, il valore sfuma verso lo sfondo in quelli scuri (skin chiara: la copia è la tonalità scura). Il lampeggio precedente con `color` + `text-shadow` ridisegnava il testo a ogni frame, in software perché l'app disattiva il GPU compositing (~307 → ~123 ms di CPU per lampeggio misurati sotto Xvfb). In vista compatta il nome dell'account, che è a sua volta un `::before`, si attenua soltanto; un odometro che scorre non ha copia; un valore principale non aggiornato resta attenuato e non lampeggia. Le barre sono ritagliate dal loro binario e non hanno glow. Il timer viene cancellato quando termina l'allarme, si disattiva l'impostazione, si richiede reduced motion o il documento viene nascosto/ridotto a icona.
- La percentuale principale fa scorrere verso l'alto le cifre cambiate con una transizione `translateY` ease-out di 700 ms. Primo rendering, cambi di account/finestra/lingua e segnaposto sono immediati. I separatori decimali e delle migliaia restano fermi; a transizione conclusa torna testo semplice e il valore completo resta sempre disponibile alle tecnologie assistive.
- Durante ogni aggiornamento (widget, timer, tray o Impostazioni), un segmento sottile nel colore d'accento, con `box-shadow` morbido statico, percorre tutti e quattro i bordi tramite `transform`. Le coordinate del viewport seguono ridimensionamento e vista compatta. `refreshOnce()` invia l'evento tipizzato `usage:refreshing` con `true` prima di ogni esecuzione; il preload lo espone come `onUsageRefreshing`. L'evento esistente `usage:update` termina gli aggiornamenti riusciti; un'esecuzione fallita invia `usage:refreshing` con `false` perché non seguirà uno snapshot. Entrambi i segnali saltano le finestre del widget assenti o distrutte. Il widget avvia inoltre l'indicatore in modo ottimistico quando richiede un aggiornamento.
- Le frecce del consumo istantaneo (#66, #304) mostrano il trend istantaneo calcolato dal core (D-3.28 di docs/PACING.md, `trend` dello snapshot): `renderer/instantFlow.ts` converte `accelerating` in frecce a destra, `slowing-down` in frecce a sinistra, `steady` o l'assenza di trend in nessuna freccia, a una velocità fissa (18 px/s, un periodo di 48 px in 2,7 s). Occupano tutta la barra: nessuno scarto dal target (`flowSpan` e la zona morta ±15% sono stati tolti) e nessuna regola sui giorni liberi (approccio di #302). Uno strip separato, ritagliato e a bassa opacità scorre di un periodo esatto di 48 px usando solo `translateX`; nessuna animazione di background-position, paint/layout o loop JS per frame. Lo strip si muove solo sotto `.motion-effects`: con animazioni disattivate, reduced motion o finestra nascosta è fermo, così la tendenza non si perde mai. **Scelta (#477):** il movimento resta fluido anche se usa CPU per tutto il tempo in cui è visibile, perché l'app compone in software (`app.disableHardwareAcceleration()`, #99): circa 18 ms al secondo sotto Xvfb, contro 2 con le frecce ferme. Il movimento a scatti costava meno (4–11 ms con un timer JS, 8–15 con `steps()` in CSS) ma era meno gradevole; uno sfondo traslato (`background-position`) costava il doppio (35 ms), perché ridisegna a ogni fotogramma. Chi vuole consumo zero disattiva le animazioni.
- Le sezioni native `<details>` del consiglio e degli insight locali si aprono e chiudono in 200 ms: il corpo sfuma e scorre mentre FLIP accompagna le sezioni sottostanti. In chiusura il corpo viene tolto dal flusso una sola volta, mantenendolo visibile in posizione assoluta; `open` viene rimosso solo a fine effetto. Si intercetta il click del `<summary>`, mantenendo attivazione da tastiera e semantica accessibile native.
- Passando alla vista completa la finestra viene prima ridimensionata, poi le sezioni aggiuntive entrano con una sfumatura e uno scorrimento di 200 ms. Tornando alla compatta, escono prima del ridimensionamento e restano invisibili fino alla risposta IPC. La freccia punta in alto nella compatta, in basso nella completa, con rotazione di 180°. `layoutMotion.ts` gestisce FLIP, Web Animations API e sequenza delle chiamate IPC: i click ripetuti completano gli effetti in corso e prevale l’ultima scelta, senza resize concorrenti. Il main process mantiene il ridimensionamento immediato esistente.

Si animano solo `opacity`/`transform` (`renderer/style.test.ts` controlla ogni `@keyframes`): niente ombre, filtri, gradienti animati, `offset-path`, loop JS per frame o animazioni del tray. Con l'impostazione disattivata, valori immediati, glow rosso senza lampeggio e frecce ferme; ruota solo l'SVG del pulsante di aggiornamento mentre è in corso. Con `prefers-reduced-motion: reduce` si ferma ogni movimento (incluse le transizioni hover) e l'aggiornamento appare come icona attenuata con tooltip localizzato «Aggiornamento…». I cambi di visibilità cancellano i timer, completano le transizioni delle cifre e del layout (anche disattivando il motion) e rimuovono le classi di animazione del refresh; riaprendo la finestra riparte l'attesa intera di 10 s. Le verifiche visive delle tre skin nelle due lingue e le misure CPU a finestra aperta (idle/allarme/refresh, metodo `app.getAppMetrics()` in [EVOLUTION.it.md](EVOLUTION.it.md)) vanno eseguite sul desktop del proprietario: Electron è bloccato nella sandbox di implementazione.

**Always-on-top:** toggle in impostazioni e nel menu del tray, applicato con `win.setAlwaysOnTop(bool, 'floating')`; persistito e riapplicato all'avvio.

**Vita della finestra (#138):** la finestra del widget esiste solo mentre è aperta — l'app vive nel tray, non nella finestra. Ogni percorso di chiusura (il pulsante chiudi `window:close`, il toggle del tray, una scorciatoia del SO come Alt+F4/Cmd+W) **distrugge** la `BrowserWindow`; ogni percorso di apertura (click sul tray, voce di menu del tray, `activate` del dock su macOS, click su una notifica di ritmo, una nuova istanza che parte) la crea di nuovo se manca, con posizione, dimensione, skin, stato compatto e always-on-top salvati. Il ciclo di vita è `main/widgetWindow.ts` (`WidgetWindowManager`), collegata in `main.ts` tramite `liveWidget()`; `main/windows.ts` si limita a costruire le finestre. Conseguenze: il poll ogni minuto, il tray e le notifiche continuano senza finestra; il poll del cursore (`startWindowHoverPolling`) gira solo se una finestra esiste; una scrittura dei bounds ancora in attesa del debounce viene eseguita alla chiusura (`flushMainWindowBounds` in `main/windows.ts`), così l'ultima posizione non va persa; un widget ricreato preleva subito l'ultimo snapshot tramite `usage:get` e chiede una lettura ai provider solo se non ce n'è ancora uno, quindi aprire il widget non costa letture; l'account e la finestra mostrati e le sezioni chiuse passano al processo main a ogni cambio (`panel:save`, solo in memoria) e tornano all'apertura (`panel:get`); un widget minimizzato viene ripristinato, non distrutto, dal click sul tray; un cambio skin ricostruisce la finestra solo se è aperta — chiusa, la prossima apertura usa già la nuova skin. La finestra Impostazioni è indipendente: chiuderne una non influenza l'altra, e con entrambe chiuse l'app resta viva e esce solo da "Esci" nel tray. L'app non ha lock single-instance (due istanze devono vedersi le scritture nello store), quindi ogni istanza possiede la propria finestra.

---

## 3. Contenuto informativo del widget

Corpo centrale — numero grande "current usage": la finestra di quota più critica al momento (quella con `utilization` più vicina al reset o più alta in %), con etichetta di quale finestra è (es. "Limite settimanale: 62%").

Sotto, un grafico a barre/linea dei **picchi giornalieri**, selezionabile settimana/mese, con overlay della linea di budget ideale (pacing lineare) per vedere a colpo d'occhio se si è sopra o sotto.

*(Implementato così dopo EVOLUTION.md punto 1 — prima il grafico mostrava la % cumulata per giorno, un calco della dashboard del provider.)* Ogni barra è il **consumo di quel giorno** (`pacing/advice.Deltas`: differenza con la base del giorno `dayStartUsed`, o col giorno precedente per i punti più vecchi, reset esclusi), accanto a una barretta con la quota uniforme di un giorno lavorativo pieno (colorata per la parte lavorativa di quel giorno, grigia per il resto: metà in una mezza giornata, tutta in un giorno libero) e a una linea tratteggiata con il **budget mobile** (`pacing/advice.Chart`): su un giorno passato quanto era disponibile quella mattina (quanto restava a inizio giornata sulle unità lavorative da quel giorno al reset, per l'unità del giorno), oggi il budget di oggi, e sui 2 (vista 7 giorni) o 5 (vista 30 giorni) giorni a venire la quota restante ridistribuita — una giornata pesante abbassa la linea dei giorni successivi. Barre oltre il budget di quel giorno in `--warning`. I giorni di un periodo precedente mostrano solo il consumo. Lo spazio di oggi ha una fascia di sfondo leggera. Non mostrato per finestre `rolling-hours`. Se l'account ha più finestre di quota, sopra al valore corrente c'è una **lista con verdetto** calcolato dall'app (`pacing/outlook.Judge`), la critica per prima (a parità di utilizzo quella con pacing), al posto delle tab che affiancavano solo le metriche del provider. Il verdetto si basa sulla **quota restante ripartita** (`pacing/outlook.Redistribute`: quanto resta ora diviso sulle unità lavorative da oggi in poi, accanto alla quota uniforme del periodo): a rischio sotto metà della quota uniforme, *quota ridotta* sotto il 95%, in linea entro ±5%, *margine* sopra — con la quota per giorno lavorativo nel testo. Non richiede storico, quindi c'è dal primo aggiornamento del mattino, e dopo una giornata pesante dice quanto resta da spendere invece di estendere quella giornata a tutto il periodo. Le finestre `rolling-hours` mantengono il verdetto su proiezione/autonomia; esaurita e nessun pacing invariati.

**Valore per token** *(EVOLUTION.md punto 4, solo account Claude con insight locali)*: "Resa" = token di output delle sessioni Claude Code locali per 1% di quota consumata (`pacing/insights.TokenYield`, con trend), e un consiglio causale su contesto ampio (`pacing/insights.ConsumptionCause`) mostrato **solo** se il segnale è netto. I token contano nel giorno locale di ogni risposta, subagent compresi (core Go, #298; fino a #299 l'SDK attribuiva ogni sessione al giorno di ultima modifica).

Riquadro metriche *(dalla v0.6.7 ogni metrica è calcolata dal core Go, `gocore/internal/pacing`; i nomi `budget.*` qui sotto sono le funzioni TypeScript originali, le definizioni sono in docs/PACING.it.md)*:

- **Token (o % quota)/giorno lavorativo corrente** — richiesto. *(Implementato come "Oggi: usato / budget", `pacing/outlook.TodayBudget`:)* budget di oggi = quanto restava a inizio giornata diviso sulle unità lavorative da oggi in poi, fisso per la giornata salvo un reset durante il giorno (PACING D-3.35); il consumo di oggi è misurato dalla base del giorno (`DailyUsagePoint.dayStartUsed`, esatta anche nel giorno di un reset). Oltre `PACE_ALERT_RATIO` (1,5×) parte una notifica di sistema, al massimo una al giorno per account — la sola soglia dell'80% arrivava troppo tardi (un consumo forte il primo giorno del mese passava inosservato).
- **Andamento settimanale** — richiesto (il grafico sopra)
- **Indice di efficienza** — richiesto. *(Aggiornato: nel widget lo sostituisce il ritmo percentuale, il suo inverso in percentuale, e le stelle sono diventate una costanza simmetrica, HYP#67, docs/PACING.md D-3.30, D-3.22.)* Proposta di formula: rapporto tra ritmo di consumo ideale e ritmo reale, calcolato sulle **unità lavorative** trascorse (non giorni di calendario):
  `efficiencyIndex = (idealPace) / (actualPace)` dove `idealPace = 100% / unitàLavorativeTotaliNelPeriodo` e `actualPace = utilizationAttuale / unitàLavorativeTrascorse`. Valore intorno a 1 = in linea; >1 = si sta usando meno del previsto (margine per usare di più); <1 = si sta consumando più veloce del sostenibile.
- **Previsionale** — richiesto: proiezione dell'utilizzo a fine periodo, estrapolando il ritmo sulle unità lavorative rimanenti. Il ritmo mescola al 50% la media del periodo con gli ultimi 3 giorni lavorativi completati (`pacing/pace.RecentPace`), così un cambio di abitudini si vede subito; non limitato a 100% (es. "227%" dice di quanto si sforerebbe). Il tempo trascorso conta la parte di oggi già lavorata (`pacing/pace.TodayActivity`). Con meno di 2 unità lavorative trascorse previsionale e autonomia sono indicati come *stima preliminare* e i consigli basati su di essi sono saltati. Rating, picco/media e streak contano solo i giorni conclusi (lo 0% della giornata in corso valeva come giornata perfetta).
- **Giorni alla scadenza** — richiesto: sia giorni di calendario sia giorni **lavorativi** rimanenti (spesso più utile).
- **Giorni di autonomia stimati** *(aggiunta)* — a quanti giorni lavorativi si esaurirà la quota mantenendo il ritmo attuale, utile quando è < giorni alla scadenza (segnale di rischio più diretto del solo indice di efficienza). *(Aggiornato:)* mostrata solo in quel caso — altrimenti ripeteva il previsionale (`renderer/visibility.ts`).
- **Picco massimo vs media giornaliera** *(aggiunta; calcolato sui delta giornalieri, `pacing/advice.Summarize`)* — per capire se i problemi sono concentrati in giornate anomale o distribuiti. *(Aggiornato:)* mostrato da due giorni completi in poi.
- **Streak sotto budget** *(aggiunta)* — giorni lavorativi consecutivi entro il budget ideale, per rinforzo positivo leggero (in linea con "sobria", quindi solo un numero, non badge/gamification vistosa). *(Aggiornato:)* nascosto finché è 0; un giorno lo interrompe se ha superato il suo budget mobile — gli stessi giorni rossi nel grafico.
- **Vista combinata multi-servizio** *(aggiunta, se entrambi Claude e Copilot attivi)* — un indicatore di "salute generale" che aggrega le percentuali delle finestre più critiche dei due servizi, utile per uno sguardo d'insieme prima di aprire il dettaglio.
- **Tips/consigli del giorno** — richiesto. *(Implementato:)* ricavati dai dati reali da `pacing/advice.TipCandidates` (core Go) (condizioni esplicite sulle metriche calcolate, mai una frase generica); *(aggiornato:)* solo consigli che aggiungono un'azione o una causa — tolti quelli che ripetevano gauge, previsionale o quota ridistribuita, e senza consiglio la sezione è nascosta; `agents/advisor.ts` (Claude Sonnet, cache 24h come da `CLAUDE.md`) è ancora uno stub.

---

## 4. Tray (system tray) cross-platform

`Tray` nativo Electron con icona per piattaforma (asset `.ico`/`.png`/`.icns` gestiti da `electron-builder`). Comportamento uniforme proposto:
- Click sinistro → apre/chiude la finestra principale: la chiusura distrugge la finestra, l'apertura la crea di nuovo se manca (#138; su macOS il click sinistro apre di norma il menu: apri/chiudi è quindi anche una voce di menu esplicita, per coerenza su tutte le piattaforme).
- Click destro (o click su macOS) → menu contestuale: Mostra/Nascondi, Impostazioni, Aggiorna ora, Always-on-top (toggle rapido), Esci; più "Aggiornamento disponibile (X)…" quando c'è una nuova versione.
- Tooltip icona: percentuale della finestra critica di ogni account (es. "Claude 62% · Copilot 40%"), dati non aggiornati segnalati (`main/traySummary.ts`).
- Badge di utilizzo (`main/trayBadge.ts`): selezione, tracking Auto, rilevamento avvisi, voci del menu e bitmap sono funzioni pure; il wiring Electron resta in `main/tray.ts`. `ui.trayBadge = { view, critical }`, dove `view` è `{ mode: 'off' }`, `{ mode: 'auto' }` (predefinito), oppure `{ mode: 'manual', accountId, windowId }`; `critical` è attivo per default. Il main persiste la scelta e pubblica `TrayViewState` (selezione, vista effettivamente mostrata, voci radio) tramite `view:get` / `view:update` nel contratto IPC condiviso; la selezione cambia solo dal menu del tray o dalle Impostazioni (`settings:set`), mai dal pannello. Tray e Impostazioni elencano Disattivato, Auto, poi ogni account · finestra. Ogni cambio di vista/snapshot ricostruisce il menu nativo.
- Auto segue l'ultimo account con un contatore aumentato rispetto allo snapshot precedente, ignorando risultati stale, nuove finestre e totali cambiati; aumenti simultanei usano il `lastUpdatedAt` più recente, con ordine stabile degli account a parità. Parte dall'utilizzo più alto e resta fermo durante l'inattività o dopo un reset. Il numero viene dalla finestra critica dell'account. In ogni modalità (Disattivato, Auto, Manuale) un clic nel pannello sposta solo la vista locale del pannello; in Auto e Disattivato il pannello la mantiene, in Manuale resta finché la selezione non cambia. Altrimenti in Manuale il pannello mostra la vista selezionata, anche quando il badge non può disegnarla (una finestra senza percentuale), e la vista effettiva del badge solo finché quella selezionata manca; un cambio di selezione dal tray o dalle Impostazioni arriva al pannello. Un account senza finestre di quota si apre in locale in ogni modalità, finché la selezione non cambia. Un account disabilitato o una finestra assente conserva la preferenza Manuale e la voce disabilitata selezionata, mostrando temporaneamente Auto; al ritorno si ripristina. Le vecchie stringhe migrano in `store/migrate.ts`: off → Disattivato, critical → Auto con avvisi attivi, id account → Manuale sulla finestra critica in cache (oppure finestra null risolta una sola volta al primo snapshot utile).
- Avviso critico: ogni altra finestra in eccesso (`pickAlerts`: al ritmo attuale si esaurisce prima del suo reset, l'`overuse` dello snapshot, HYP#68; dall'uso più alto, i valori stale mantengono il segno) compare a turno ogni 2 s come `!NN`, poi torna la vista normale (normale → `!97` → `!84` → normale); il tooltip nomina ogni account. Windows/Linux disegnano una bitmap arrotondata da 32 px con glifi bianchi 3×5: colorati sulla scala del ritmo (HYP#65), grigio se stale. macOS mantiene l'icona e usa il titolo (`62%`, `*` se stale). Critical controlla ogni altra coppia account/finestra per un eccesso: finché esiste un avviso un timer di 2 s esegue il ciclo descritto sopra, avvisi in rosso con `!95` (`100` perde `!` per entrare); macOS usa `!95%`. Questa informazione è indipendente da `ui.animations`. I valori del badge sono memorizzati fra aggiornamenti; il timer non legge lo store. Nessun timer in assenza di avvisi, con badge/avvisi disattivati o dopo l'uscita. Nessun overlay della barra applicazioni Windows; Linux richiede StatusNotifier (es. estensione AppIndicator su GNOME).
- Verificato su tray reali (2027-01-01, HYP#207) eseguendo `createTray` con percentuali inventate: una e due cifre, `100`, valore non aggiornato e ciclo degli avvisi. Windows 11 con scala 100% disegna la bitmap da 32 px a 16 px e ogni numero resta leggibile, compresi `100` e `!96`, quindi non serve una variante più piccola; l'icona è stata vista anche su una barra scura. GNOME 48 (Debian 13, Wayland) con l'estensione AppIndicator: leggibile e aggiornato sul posto; senza estensione non compare alcuna icona. macOS 26 (runner ospitato, schermo 1x): il titolo mostra `57%`, `63%*`, `!96%` accanto all'icona e si aggiorna. Non verificati: altre scale di Windows, uno schermo Retina, KDE.

---

## 4b. Aggiornamenti dell'app (issue #5)

- **Cosa fa:** all'avvio (dopo ~10s, solo app pacchettizzata) e ogni 24h, `services/updates.ts` legge l'elenco delle Release GitHub del progetto e confronta la versione più alta (semver con pre-release, bozze escluse; le pre-release GitHub solo se la versione installata è una pre-release) con `app.getVersion()`. Se è più recente: notifica di sistema una sola volta per versione (`updates.notifiedVersion`), voce nel menu tray e card "Aggiornamenti" in Impostazioni con "Scarica X" (apre nel browser il pacchetto per l'OS in uso) e "Controlla ora". Disattivabile (`updates.autoCheck`).
- **Endpoint:** `GET https://api.github.com/repos/suppressio/aipermiler/releases` (API REST ufficiale, anonima, 60 richieste/h per IP: ampio margine). **Non** `/releases/latest`: la CI pubblica ogni release come pre-release (`releaseType: "prerelease"`) e il proprietario promuove a mano quelle provate, quindi serve l'elenco completo. Le pre-release possono contenere build ancora da provare: a chi usa una release normale vengono proposte solo release normali, a chi usa una pre-release anche le pre-release più recenti. Nessun dato dell'utente nella richiesta.
- **Scelta del pacchetto:** `.exe` su Windows, `.pkg` della stessa architettura su macOS, o il `.dmg` di una release più vecchia senza `.pkg` (la CI produce solo arm64: su un Mac Intel si apre la pagina della release), `.AppImage` se l'app gira come AppImage (`process.env.APPIMAGE`) altrimenti il `.deb` completo (app + core, mai quello del solo core, #386) su Linux.
- **Perché niente installazione automatica (electron-updater):** scelta dell'utente — nessuna dipendenza nuova, e con pacchetti non firmati l'aggiornamento in-app non funzionerebbe comunque su macOS. L'URL aperto viene sempre dallo store (scritto dal main) e deve iniziare per `https://github.com/suppressio/aipermiler/`, mai da un valore passato dal renderer.

## 4c. Lingua dell'interfaccia (multilingua)

- **Lingue:** inglese (primaria) e italiano. `ui.language`: `'auto'` (italiano se la lingua del sistema è `it*`, altrimenti inglese) oppure una scelta esplicita; applicata subito a widget, Impostazioni e tray, senza riavvio.
- **Nessuna libreria:** dizionari piatti tipizzati + `Intl` per numeri e date. Il renderer non ha bundler, quindi non può importare da `node_modules`; per due lingue un dizionario per processo basta. `en.ts` è il riferimento, `it.ts` è tipizzato sulle stesse chiavi: una chiave mancante o in più non compila.
- **Ogni processo possiede i propri testi** (due progetti TypeScript separati): `renderer/i18n/` per l'interfaccia (compresi consigli del giorno e verdetti), `main/i18n/` per tray, notifiche, finestre di dialogo, finestra di login e pagina di callback OAuth.
- **Dati, non frasi:** i tip del core (`pacing/advice`) sono `{ key, params }` e la frase la compone il renderer; le etichette delle finestre di quota si traducono per `id`. I messaggi d'errore tecnici dei service restano in inglese (sono codice); il main li incornicia nella lingua dell'utente nei casi noti (sessione scaduta).
- **Testo nell'HTML:** inglese di default + attributi `data-i18n`, `data-i18n-title`, `data-i18n-aria-label`, `data-i18n-placeholder`.
- **Codice e documenti:** il codice è tutto in inglese; i documenti per umani esistono in inglese (`X.md`) e italiano (`X.it.md`).

## 5. Evoluzioni future (non implementate ora, solo predisposte)

**Integrazione con strumenti grafici esterni (Rainmeter, KDE Plasma, ecc.):**
Per non doppiare la logica, `budget.js` e il calcolo delle metriche restano moduli puri nel main process, richiamabili sia dal canale IPC verso il renderer sia — in futuro — da un piccolo **server HTTP locale in loopback** (`127.0.0.1`, token di accesso locale generato all'avvio) che espone un endpoint read-only tipo `GET /api/status` con lo stesso JSON usato internamente. Rainmeter può leggerlo con un plugin WebParser/JSON; un Plasmoid KDE con una piccola QML che fa fetch periodico. *(Aggiornato:)* il server loopback esiste: è il servizio sempre attivo del core, su una porta casuale scritta in `api.json` con un token generato a ogni avvio (docs/CORE-CLI.it.md); nessun endpoint `/api/status` per widget esterni, per ora.

**Analisi di utilizzo avanzata (modello usato, numero di agenti, attività parallele):**
Per Claude Code questi dati sono già presenti nei JSONL locali (modello, conteggio token per tipo, id di sessione) — quindi è la fonte più ricca e a costo quasi zero da cui partire per questa funzionalità. Per l'uso via webapp claude.ai e per Copilot i dati disponibili sono più poveri (solo utilizzo aggregato). Predisponiamo lo schema `history.dailyUsage` con un campo opzionale `meta` (ignorato dall'aggregazione v1) per non dover fare migrazioni quando arriverà questa funzione:
```js
{ date, accountId, windowId, used, meta: { model?, sessionId?, parallelAgents?, activityType? } }
```

**Retrospettiva e direzioni future non decise:**
Dopo la chiusura dell'MVP (Giorno 3), l'utente ha aperto una retrospettiva concettuale sulla direzione del progetto (staccarsi dalla vista dei provider, separare dati/backend da UI con un'API interna, genericità multi-provider, ridefinire "efficienza" verso il valore-per-token, costo in risorse di Electron in modalità solo-tray). Spostata in un documento dedicato per non mischiare "cosa si sta costruendo" (questo file) con "direzioni non ancora decise, in valutazione costi/benefici" — vedi **`EVOLUTION.it.md`**.

---

## 6. Impatto sulla struttura file (rispetto allo scheletro in `CLAUDE.md`)

Aggiunte proposte in Sessione 2 (confermate e implementate):
- `renderer/settings.html` + `renderer/settings.ts` + `renderer/settings.css` — finestra impostazioni separata.
- `main/windows.ts` — creazione/gestione delle due `BrowserWindow` (skin pieno/trasparente) e della finestra impostazioni, per non appesantire `main.ts`. `main/widgetWindow.ts` — ciclo di vita della finestra widget (creata all'apertura, distrutta alla chiusura, #138); `main/windowBounds.ts` — la regola pura di persistenza dei bounds (cosa di un move/resize viene salvato, compatto vs pieno).
- `main/tray.ts` — logica tray isolata.
- `budget.ts` — esteso per multi-finestra, efficienza, previsionale, autonomia stimata (resta comunque un modulo puro, testabile con `budget.test.ts` come richiesto in `PLAN.md`).

Aggiunte ulteriori in Giorno 2, Sessione 1 (services layer reale):
- `main/claude-auth.ts` — cancella le sessioni claude.ai salvate dalle versioni precedenti; l'app non accede più a claude.ai (#140).
- `services/_http.ts` — helper HTTP condiviso tra i due service (timeout esplicito, errori leggibili, mai `null` silenzioso — regola CLAUDE.md).
- Migrazione a TypeScript (feedback utente, dopo Giorno 2 Sessione 1): tutti i file convertiti a `.ts`, tipi condivisi in `types/index.ts`, test con `node:test` (`budget.test.ts`, `services/*.test.ts`, `tests/integration/*`). Dettagli in CLAUDE.md §"Build e test".
- `store.history.lastGood.<accountId>` — cache dell'ultimo snapshot riuscito per servizio, usata come fallback quando una fetch fallisce (mostrato in UI con timestamp e indicazione "dato non aggiornato").

Le aggiunte successive sono elencate nella struttura del progetto di `AGENTS.md` (registro account e provider, normalizzazione dello store, i18n, controllo aggiornamenti).

---

## Domande aperte confermate prima di scrivere il codice (storico)

1. Generalizzare `fetchUsage()` al modello multi-finestra (§0), o partire da una versione semplificata (una sola finestra "principale" per servizio)? → multi-finestra, adottato.
2. La formula di efficienza del §3 è utile così? → adottata.
3. Confermare le aggiunte proposte (giorni di autonomia stimati, picco vs media, streak, vista combinata)? → implementate le prime tre.
4. Tray: "click sinistro = toggle, click destro = menu" su tutte le piattaforme? → adottato, con mostra/nascondi anche come voce di menu.
