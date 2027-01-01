🌐 [English](EVOLUTION.md) | **Italiano**

# Evoluzione del progetto

> Registro datato di come è cambiato il progetto: la retrospettiva aperta dopo l'MVP, poi sezioni `## Aggiornamento (AAAA-MM-GG)`, la più recente in fondo, con le decisioni, i cambiamenti fatti e la storia delle release fino alla v0.7.0. Il design attuale è in [ARCHITECTURE.it.md](ARCHITECTURE.it.md) e [PACING.it.md](PACING.it.md); il piano originale dei tre giorni in [PLAN.it.md](PLAN.it.md).

---

## Cornice di base (assunzioni confermate dall'utente, 2026-08-31)

Queste assunzioni correggono/restringono lo scope rispetto a una prima lettura più "aperta" delle direzioni sotto — vanno tenute presenti in ogni valutazione successiva:

- **L'utente è e rimane il dev**, proprietario di un suo budget di crediti (acquistato da sé, ottenuto col piano free, o assegnato dalla propria azienda). Non c'è un pubblico multi-utente da servire.
- **Un agente o un CLI esterno che consulta i dati dell'app agisce per conto del dev**, non è un consumer estraneo — è un'estensione dello stesso utente, non un pubblico terzo a cui garantire un contratto stabile nel tempo. Questo abbassa il costo/rischio percepito di un'eventuale API locale (punto 2 sotto), ma non lo azzera: un processo locale non autenticato resta comunque raggiungibile da qualunque altro processo sulla stessa macchina, non solo da strumenti del dev.
- **Va bene che sia una trasformazione grande**, non solo un refactor interno — l'utente la definisce esplicitamente un'**evoluzione**, non un problema da minimizzare.
- **Il debito tecnico ereditato va risolto man mano**, non tutto subito (es. il bug aperto della tab Copilot dopo login, `workSchedule.hoursPerDay` non ancora usato da `budget.ts`) — nessuna urgenza dichiarata su questi, restano nel changelog di `CLAUDE.md`.
- **L'interfaccia è considerata relativamente matura** (skin, drag, tab, icone — lavoro recente giudicato sufficiente per ora). Il gap più sentito non è nella UI in sé ma nel fatto che i contenuti mostrati restano troppo vicini a quello che Anthropic già offre nella propria dashboard.

---

## Le 5 direzioni

1. **Staccarsi dalla vista del provider.** L'obiettivo non è mostrare gli stessi numeri/grafici che Claude o GitHub già espongono nelle loro dashboard, ma decidere autonomamente quali dati aiutano davvero l'efficienza. Le metriche derivate già esistenti (`efficiencyIndex`, gauge istantaneo/sostenibile, rating a stelle, `generateDailyTip`) vanno già in questa direzione; restano invece un calco diretto della UI del provider il grafico "Andamento settimanale" (stesso bar-chart-per-giorno di claude.ai) e le tab per finestra di quota (semplice affiancamento delle due metriche che Anthropic espone).

2. **Separare dati/backend da UI, con un'API interna.** `main.ts` oggi mischia orchestrazione fetch, calcolo snapshot (`computeAccountSnapshot`/`computeWindowSnapshot`) e IPC/broadcast nello stesso file, con il calcolo snapshot scritto contro lo store di Electron (non puro come `budget.ts`). L'obiettivo è che i dati vengano prima dell'interfaccia — la UI è un "favore", non il prodotto. L'app deve poter vivere di solo tray di sistema (il main process già gira headless a finestra chiusa — questa parte esiste già), esponendo gli stessi dati anche fuori dal proprio renderer: un agente che si costruisce il proprio MCP sopra, o un client indipendente scritto da altri (es. un CLI in Go), entrambi però sempre per conto del dev proprietario dei dati.

3. **Genericità multi-provider (OpenAI, z.ai, altri).** Il contratto già imposto da CLAUDE.md (`fetchUsage(credentials): Promise<RawAccountUsage>` con `QuotaWindow` normalizzato) è già una base adatta ad aggiungere provider nuovi a livello di singolo service. Il vero collo di bottiglia è più in alto: `AppSettings.accounts` ha due soli slot nominati (`claude`/`copilot`), non un registro dinamico — così come i pannelli Impostazioni e le tab account nel widget.

4. **Ridefinire "efficienza" da pacing a valore-per-token.** Le metriche `efficiencyIndex`/`efficiencyRating` misurano oggi quanto il ritmo di consumo reale si discosta da un ritmo ideale per non esaurire la quota — non se quel consumo è speso bene. Il segnale per un'analisi di valore-per-token esiste già ma è isolato: gli insight locali (oggi il core Go, `gocore/internal/insights`) leggono dimensione contesto, durata sessione, uso tool/MCP, ma oggi è un pannello informativo scollegato dai numeri di consumo quota (e copre solo Claude, non Copilot). Il salto di valore sarebbe incrociare le due fonti per un consiglio azionabile ("consumi in fretta *perché* X") invece di un solo termometro.

5. **Costo in risorse di Electron, anche a finestra chiusa.** Anche in modalità solo-tray il processo main e buona parte del runtime Chromium/GPU restano residenti per tenere viva l'icona e il polling — un carico di lavoro concettualmente semplice paga l'overhead di un browser completo. Si aggancia al punto 2: se il core viene estratto come processo Node autonomo, si apre la possibilità che il pezzo sempre-attivo non sia più Electron. Tradeoff da non sottovalutare: tray icon e avvio automatico al login sono oggi forniti gratis e cross-platform da Electron; toglierlo dal pezzo sempre-attivo richiede reimplementarli per piattaforma.

---

## Punti di attenzione emersi dall'analisi "dall'esterno"

- I 5 punti non sono iniziative indipendenti: sono la stessa direzione (da "widget" a "piattaforma dati personale sull'uso AI, con la UI come un client fra tanti") vista da 5 angolazioni.
- L'ironia strutturale del punto 2: l'app ha già tutta una disciplina di diagnostica per quando *l'API di un provider* cambia formato sotto di lei (`FormatDriftError`). Se l'app stessa diventa un'API consultata da altri strumenti del dev, dovrà affrontare lo stesso problema al contrario (stabilità del proprio contratto nel tempo) — non c'è ancora un pensiero su come. Risposta in #26: contratto versionato con fixture condivise, vedi [CORE-CLI](CORE-CLI.it.md).
- Tensione non banale tra punto 1/3 (parità tra provider) e punto 4 (l'insight più ricco esiste solo per Claude via file locali): più si investe nell'analisi profonda, più il prodotto diventa asimmetrico a favore di Claude.
- Il punto 5 è oggi un'ipotesi non misurata: nessuno ha ancora verificato quanta RAM/CPU consumi realmente l'app in modalità solo-tray su una macchina reale — prima di investire in una soluzione (costosa: demone indipendente + packaging/autostart per piattaforma), vale la pena quantificare il problema.
- Esiste un'alternativa a basso costo per buona parte del bisogno del punto 2: un comando CLI headless on-demand (es. `--json`/export) invece di un server sempre attivo con autenticazione di rete — vedi riga "2b" nella tabella sotto.

---

## Valutazione costi/benefici

| # | Direzione | Beneficio | Costo | Rischio | Dipendenze |
|---|---|---|---|---|---|
| **1** | Staccarsi dalla vista del provider (grafico/tab propri, non calco di Anthropic) | Alto — differenzia realmente il prodotto dalla dashboard Anthropic; le metriche derivate esistono già, manca la gerarchia visiva giusta | Basso — nessuna infrastruttura nuova, principalmente decidere cosa promuovere e cosa degradare in UI | Basso, reversibile | Nessuna — può partire subito |
| **2a** | Estrarre un core puro (fetch+snapshot) da `main.ts` | Medio diretto, alto come prerequisito — sblocca 2b/2c, testabilità, riuso | Medio — refactor vero, ma coperto da 91+ test esistenti, basso rischio di regressione | Basso | Nessuna |
| **2b** | CLI headless on-demand (`--json`/export) invocato dal dev o da un suo agente | Alto rispetto al costo — copre "l'agente fa il volere del dev" senza rete, porte, demoni | Basso, si appoggia su 2a | Basso — nessuna superficie di rete nuova | 2a |
| **2c** | Server HTTP locale sempre attivo (accesso continuo/da remoto) | Alto ma solo se serve davvero accesso continuo, non on-demand | Alto — autenticazione locale comunque necessaria, gestione lifecycle, nodo irrisolto se vive dentro o fuori Electron | Medio — nuova superficie residente | 2a, e solo se 2b si dimostra insufficiente |
| **3** | Multi-provider genericità (schema/UI) | Basso oggi — nessun secondo provider reale ancora collegato | Medio se fatto ora e a sé; molto più basso se fatto insieme al refactor di 2a | Rischio di over-engineering per un bisogno ipotetico | Conviene farlo durante 2a, non come intervento a parte |
| **4** | Ridefinire efficienza: pacing → valore-per-token | Alto — il più vicino allo scopo dichiarato dell'app | Medio-alto — incrociare due fonti oggi separate, rischio di correlazioni deboli se fatto in fretta | Medio — un cattivo insight mina la fiducia più di nessun insight | Rende di più se fatto dopo il punto 1 |
| **5** | Ridurre il costo Electron in modalità solo-tray | Sconosciuto — nessuno ha ancora misurato quanto pesa davvero oggi | Alto se risolto per davvero (demone indipendente + packaging/autostart per 3 OS) — il punto più caro della lista | Alto: rischio di investire tanto in un problema che potrebbe essere più teorico che reale | Nessuna per la misurazione; 2a se poi si decide di agire |

---

## Sequenza suggerita

1. **Punto 1** — costo basso, beneficio alto, nessuna dipendenza.
2. **2a**, insieme al **punto 3** — toccare lo schema account una volta sola, non due.
3. **2b** — quasi gratis una volta fatto 2a.
4. **Punto 4** — dopo il punto 1, per non ripetere l'errore del pannello scollegato.
5. **Punto 5** — prima misurare il consumo reale in tray, poi eventualmente agire (il più caro di tutti).
6. **2c** — solo se dopo aver usato 2b per un po' emerge un bisogno reale di accesso continuo/da remoto.

---

## Stato (aggiornato 2026-09-30)

Scelta dell'utente: evolvere l'app "man mano con l'uso", **senza stravolgerne l'architettura** — quindi i punti 1, 3 e 4, fattibili dentro la struttura attuale (Electron + main.ts + IPC + store). Il 2a (estrazione del core) non è stato fatto: il punto 3 è stato realizzato senza di esso, a costo contenuto. Sequenza eseguita: issue #3 → punto 3 → punto 1 → punto 4, un commit per fase.

| # | Stato | Cosa è stato fatto |
|---|---|---|
| **1** | ✅ fatto | Grafico "consumo giornaliero vs budget" (delta per giorno + quota ideale, `budget.dailyDeltas`) al posto della % cumulata; lista finestre con verdetto calcolato dall'app (`budget.windowVerdict`) al posto delle tab; picco/media e streak calcolati sui delta (sul cumulato erano di fatto sbagliati). |
| **3** | ✅ fatto (con issue #4) | Registro di N account indipendenti dal provider (`AccountConfig[]`, parte comune + parte specifica), `main/providers.ts` per ciò che dipende dal provider, tabella account in Impostazioni, migrazione automatica dallo schema a due slot (`store/migrate.ts`). Una partition Electron per ogni account Claude: risolve il bug del logout che non cancellava la sessione. Aggiungere un provider nuovo (es. OpenAI) = un service con `fetchUsage` + un ramo per ogni funzione di `main/providers.ts` + un template di dettaglio in `settings.html`. |
| **4** | ✅ fatto (prima versione) | "Resa" (token di output per 1% di quota, con trend) e consiglio causale su contesto ampio, mostrato solo con segnale netto. Resta la **tensione** annotata sopra: esiste solo per Claude (unica sorgente locale). Limite noto: una sessione è attribuita al giorno della sua ultima modifica (l'SDK non espone l'orario dei messaggi). |
| 2a/2b/2c, 5 | ⏸ non affrontati | Come da sequenza suggerita; il punto 5 resta da **misurare** prima di qualunque intervento. |

## Domande aperte / prossimo passo

- Verificare con l'uso reale se le soglie di `consumptionCause` (≥5 giorni, ≥1.5×, ≥20 punti) sono troppo severe (la frase non compare mai) o troppo lasche.
- Misurare il punto 5 (RAM/CPU in modalità solo-tray) prima di decidere se affrontare 2a/5.

## Aggiornamento (2026-10-01): 2a diventa il prossimo passo

La richiesta successiva dell'utente — rendere l'app più robusta e passare a uno sviluppo test-driven — ha cambiato la priorità del **2a**: senza estrarre da `main.ts` un nucleo puro (con lo store iniettato), la logica di orchestrazione non si può testare senza avviare Electron, quindi non si può lavorare test-first. Fatto nel frattempo: TypeScript più severo, ESLint con controllo dei tipi a zero segnalazioni e bloccante in CI, normalizzazione dello store, validazione dell'input IPC. Ordine concordato: prima un contratto IPC unico (canali + tipi condivisi tra main, preload e renderer), poi l'estrazione del nucleo (2a), con test scritti prima per fissare il comportamento attuale. 2b resta "quasi gratis" una volta fatto 2a.

## Aggiornamento (2026-10-16): misura del punto 5 — strumento pronto, numeri da raccogliere

`scripts/measure-resources.js` carica l'app compilata in un profilo usa e getta (nessun account, nessuna rete) e campiona `app.getAppMetrics()` prima con il widget aperto, poi dopo averlo chiuso (solo tray), stampando un CSV e un riepilogo di media/massimo di RAM (working set) e CPU totali su tutti i processi dell'app. È multipiattaforma: la stessa esecuzione vale su Linux, Windows e macOS:

```
npm run build
env -u ELECTRON_RUN_AS_NODE npx electron scripts/measure-resources.js 5 240 30   # minuti aperta, minuti solo-tray, secondi tra i campioni
```

**Risultato: non ancora misurato.** L'ambiente in cui è stato preparato non riesce ad avviare Electron (mancano le librerie GTK), quindi qui non si dichiara nessun valore. Da fare su macchine reali (Linux, Windows): lanciare il comando per qualche ora, aggiungere in questa sezione le righe di riepilogo e confrontare con un'app simile sempre residente nel tray misurata allo stesso modo (es. un client di chat o di sincronizzazione: "Memoria (working set privato attivo)" di Task Manager / RSS di `ps` sommato sull'albero dei processi).

Regola di decisione proposta, da confermare con i numeri: totale solo-tray sotto ~250 MB e CPU media sotto ~0,5% → **niente** (punto 5 chiuso); sensibilmente sopra ma dominato da un solo processo (GPU/renderer tenuto vivo) → prima **tuning** (es. distruggere la finestra invece di nasconderla, `app.disableHardwareAcceleration()`); solo se il tuning non basta → punto 5 (dopo 2a).

Osservazione dalla lettura del codice: il polling del cursore ogni 120 ms (`startWindowHoverPolling`) continua anche in modalità solo-tray quando `mainWindow` è nascosta e non distrutta; è il primo candidato se la CPU non risulta a riposo.

## Aggiornamento (2026-10-18): punto 5 misurato su Linux

Linux (Debian, KDE Plasma su X11, driver NVIDIA, 24 core, 62 GB di RAM), build da `next` dopo la v0.4.14-beta, `measure-resources.js 5 60 30` sul desktop vero (profilo usa e getta, nessun account). Lo script nasconde la finestra come il pulsante di chiusura del widget (`window:close` in `main.ts`), quindi il renderer e il polling del cursore ogni 120 ms restano vivi come nell'uso reale:

```
SUMMARY open: processes=4 avgMB=712 maxMB=712 avgCPU=0.02% maxCPU=0.0% samples=6
SUMMARY tray: processes=4 avgMB=711 maxMB=712 avgCPU=0.01% maxCPU=0.0% samples=117
```

Il working set sommato conta le pagine condivise tra i processi (librerie di Chromium, mappature del driver) una volta per processo, quindi sovrastima l'occupazione reale. La PSS (`/proc/<pid>/smaps_rollup`, pagine condivise divise tra chi le usa) dell'intero albero di processi, letta in modalità solo tray, era **~351 MB**: processo GPU 136 MB, browser 86 MB, renderer 55 MB, servizio di rete 26 MB, zygote e broker il resto. Una prima esecuzione che distruggeva la finestra invece di nasconderla dava ~320 MB: il renderer non c'era più, il processo GPU sì.

Lettura secondo la regola sopra: CPU a riposo (0,01% di media, il polling del cursore non si vede), memoria sopra ~250 MB e il processo GPU è la quota maggiore → prima **tuning** (#99): `app.disableHardwareAcceleration()` (il widget è HTML/SVG semplice, senza animazioni), poi distruggere la finestra alla chiusura (~30-55 MB). Ipotesi, da verificare dopo #99: il tuning potrebbe portarla a circa 180-220 MB, sotto la soglia di ~250 MB della regola. Se non ci arriva, o se un'app nativa da tray misurata allo stesso modo è molto più leggera, il punto 5 o una shell con la webview di sistema passano alla revisione architetturale (#12) con questi numeri. Non fatto: il confronto con un'altra app da tray, e Windows (#98).

**#99, 2026-10-22** (stessa macchina Linux, X11/KDE, profilo usa e getta, PSS in sola tray dell'albero di processi dell'app): `app.disableHardwareAcceleration()` l'ha portata da ~378 a ~295 MB (−83 MB, −22%), quasi tutto dal processo GPU (172 → 97 MB: Chromium tiene un processo GPU software). CPU sempre a riposo. Le tre skin si vedono correttamente, transparent-digital compresa (screenshot sul display reale). Tenuta: nettamente più leggera senza regressioni visibili, anche se ancora sopra la soglia di ~250 MB; il prossimo passo di tuning è distruggere la finestra alla chiusura. Windows non ancora verificato (#98).

**#98, 2026-10-25** (Windows, v0.4.17-beta installata, quindi accelerazione hardware già disattivata; **profilo reale** con account e rete, non quello usa e getta; sola tray per 60 min, campioni ogni 30 s, i primi 3 scartati; working set e CPU sommati su tutti i processi `ia-hypermiler`, misurati con `Get-Process` di PowerShell invece di `measure-resources.js`, così non serviva un checkout dei sorgenti; CPU % = delta dei secondi di CPU / 30 s / core logici × 100, cioè 100% = intera macchina, mentre `percentCPUUsage` nei valori Linux ha 100% = un core; nessun dettaglio per processo):

```
SUMMARY tray: processes=4 avgMB=320 maxMB=346 avgCPU=0.05% maxCPU=0.6% samples=117
```

CPU bassa anche qui, pur con il polling reale: quasi tutti i campioni pari o sotto lo 0,2% della macchina, un solo picco dello 0,6% nell'ora. Sulla scala a un core dei valori Linux (12 core logici) corrisponde a ~0,6% di media, poco sopra la soglia di ~0,5%, con un picco di ~7%: un carico piccolo in assoluto, ma non a riposo come il profilo usa e getta di Linux (0,01%). I candidati sono il polling reale e il polling del cursore a 120 ms; #138 ferma anche quest'ultimo. La memoria è scesa lentamente da ~346 a ~303 MB per campione, probabilmente perché Windows riduce il working set dei processi inattivi. Come su Linux, il working set sommato conta le pagine condivise una volta per processo, quindi sovrastima l'occupazione reale; non è confrontabile con i valori PSS di Linux qui sopra, solo in modo approssimativo con il working set sommato di Linux (712 MB, prima di #99, profilo usa e getta, strumento e sistema diversi). Lettura secondo la regola: CPU appena sopra e memoria sopra ~250 MB di poco → **tuning** (#138), non il punto 5; quale processo domini non è stato misurato su Windows, quindi si segue per analogia il dettaglio di Linux. Il passo di tuning rimasto è lo stesso di Linux: distruggere la finestra alla chiusura (~30-55 MB in PSS su Linux; il risparmio su Windows non è stimato). Dopo, la regola vale come scritta sopra: punto 5 solo se il tuning non basta.

## Aggiornamento (2026-10-22): 2a fatto (#23)

`core/usage.ts` contiene l'orchestrazione dei fetch e il calcolo degli snapshot: `createUsageCore(deps).buildUsageSnapshot(mode)` più `computeAccountSnapshot`/`computeWindowSnapshot`/`resolvePeriodBounds` e la bozza di storico. Tutto ciò che dipende da Electron è iniettato (`UsageCoreDeps`): lo store (`UsageStore`: account, ui, storico, ultimo risultato valido), il fetch dei provider, il controllo di connessione, le local insights, il testo degli errori, l'hook di format drift, l'orologio e il logger. Lo stato di backoff per account vive ora dentro l'istanza del core. `main.ts` tiene finestre, tray, IPC, timer, notifiche, il processo utility delle local insights e l'adattatore verso lo store. Il codice è stato spostato senza modifiche; `core/usage.test.ts` ne fissa il comportamento su uno store in memoria (primo refresh, rilevamento del rialzo, ripiego sui dati vecchi, backoff, cache del refresh manuale, local insights, potatura, finestre a ore vs mensili). Prossimo passo: 2b, una CLI headless sullo stesso core. Non spostati: la politica di cache delle local insights (`computeLocalInsightsIfNeeded`, avvia un processo utility di Electron) e le notifiche.

## Aggiornamento (2026-10-25): quote di Claude rimosse (#140), nuova direzione (#139)

La pagina [Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance) di Anthropic dice che gli sviluppatori di terze parti non possono offrire il login a Claude.ai nelle loro app e *"may not collect, store, or intermediate Claude.ai credentials or session tokens — sign-in to a Claude account must complete through Anthropic's own flow"*, con possibili provvedimenti senza preavviso. Catturare il `sessionKey` da una finestra di login incorporata, l'unico modo con cui questa app leggeva le quote di Claude, è proprio quel caso. #140 lo rimuove: niente login a Claude, niente fetch da claude.ai, e le sessioni salvate dalle versioni precedenti vengono cancellate al primo avvio. Gli account Claude restano per gli insight locali, che leggono solo file locali di Claude Code.

Riusare i token OAuth di Claude Code è vietato dalla stessa regola. Esistono due fonti consentite, entrambe tramite il binario non modificato di Anthropic e il suo login: il JSON della status line (`rate_limits.five_hour` / `seven_day`), che Claude Code **non** esegue nell'estensione VS Code (provato il 2026-10-25, segnalato in anthropics/claude-code#21943), e il pannello `/usage` di `claude` avviato in uno pseudo-terminale (spike #141). Tornano tramite il core in Go (#147, milestone v0.6.0); il core autonomo in Go (#139, milestone v0.7.0) è anche la risposta al punto 5: un core piccolo sempre attivo con la UI Electron come client opzionale.

## Aggiornamento (2026-10-31): budget di risorse del core Go (#145)

Misurato su Linux, `uname -m`: `x86_64`, con `go version go1.27.3 linux/amd64`. Lo scheletro espone soltanto `version` e `help`, senza provider o chiamate di rete.

| Target | Dimensione stripped (MB) |
|---|---:|
| linux/amd64 | 2,7 |
| linux/arm64 | 2,7 |
| windows/amd64 | 2,9 |
| darwin/arm64 | 2,6 |
| darwin/amd64 | 2,8 |

Per una singola esecuzione di `hypermiler version` su linux/amd64, mediane su 10 esecuzioni: **1,46 ms di wall time** e **6,4 MB di max RSS** (6.380 KiB; intervallo 6.188-6.472). Metodo: ogni target compilato da `gocore/` con `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build -trimpath -ldflags "-s -w" ./cmd/hypermiler`, versione lasciata a `dev`, dimensione = byte del file / 1.000.000. Wall time da `time.perf_counter()` attorno a `subprocess.run([binary, "version"])` in Python, un processo Python nuovo per ogni esecuzione. Max RSS da `busybox time -v` (un padre che fa fork, quindi il figlio eredita prima dell'`exec` solo i ~1,7 MB di busybox; un padre Python riporterebbe invece i propri ~14 MB).

Questa è la baseline con cui confrontare ogni passo successivo: gli adapter #148/#149 aggiungeranno un processo avviato e tempo di rete.

**Con l'adapter Codex (#148)**, stessa macchina, `codex-cli 0.163.0` reale con login (binario nativo trovato dallo shim npm nel `PATH`): un `hypermiler usage codex --json` richiede **~0,53 s di wall time** e **~0,3 s di CPU** (user + system dell'intero albero di processi), su 3 esecuzioni con `busybox time -v`. La max RSS è **~490 MB**, ed è del `codex app-server` avviato, non del core (che resta ai ~6 MB sopra): `ru_maxrss` dei figli è quella del discendente più grande. Dura mezzo secondo per refresh e non resta nulla in memoria (nessun processo `codex` dopo l'esecuzione), ma è il numero da tenere d'occhio se il ritmo di refresh diventa più rapido.

**Con l'adapter Copilot (#149)** il binario include `net/http`, TLS e il keyring (D-Bus su Linux): le dimensioni stripped salgono a **8,3 MB** linux/amd64, 7,7 linux/arm64, 8,2 windows/amd64, 7,5 darwin/arm64, 8,1 darwin/amd64 (da 2,6-2,9). Un `usage copilot` che si ferma alla lettura del keyring (nessun token salvato) richiede **~12,6 MB** di max RSS (`busybox time -v`, 5 esecuzioni), con un wall time trascurabile; una lettura reale aggiunge le chiamate a GitHub (ciascuna limitata a 10 s).

## Aggiornamento (2026-12-06): storia delle release fino alla v0.7.0

Spostata qui da `AGENTS.md` (2026-12-06). Le release dopo la v0.7.0 sono descritte nelle note delle [GitHub Releases](https://github.com/suppressio/aipermiler/releases); un riepilogo fino alla v1.0.0 si aggiunge come aggiornamento a sé a quella release (#430). Il log completo sessione per sessione è nella storia git (`CLAUDE.md` prima del 2026-10-01, `AGENTS.md` fino al 2026-12-06).

### Release

| Quando | Versione | Milestone |
|---|---|---|
| Giorno 1 | — | Ricerca sulle API (docs/RESEARCH.md v3), architettura (modello di quota a più finestre), scheletro Electron con mock |
| Giorno 2 | — | Servizi reali (endpoint interno di Claude + sessione, API ufficiale di Copilot), migrazione a TypeScript, test unitari |
| Giorno 3 | v0.1.0-beta | Notifiche, robustezza, diagnostica del format drift, primi fix su account reali, CI cross-platform |
| post-MVP | v0.1.x | Giri di UX (skin frameless, trascinamento dalla title bar, colore d'accento, Salva/Annulla), OAuth Copilot (ipotesi smentita), insight locali di Claude Code, gauge istantaneo + rating a stelle, tip basati sui dati, orario di lavoro attivabile, skin scura |
| 2026-09-30 | v0.2.0-beta | N account indipendenti dal provider con sessioni isolate (#4), grafico proprio + verdetti per finestra, valore per token, orario del reset quando cade oggi (#3) |
| 2026-09-30 | v0.2.1-beta | Fix: la lista delle finestre nascosta restava visibile passando da un account all'altro (`[hidden]` vs `display:flex`) |
| 2026-09-30 | v0.3.0-beta | Controllo aggiornamenti + download dal browser (#5) |
| 2026-10-01 | v0.4.0-beta | Robustezza: TS più rigoroso, ESLint type-aware che blocca la CI, normalizzazione dello store, validazione IPC, promise non gestite, fix dell'icona nei pacchetti; UI in inglese/italiano; codice in inglese; documenti bilingui |
| 2026-10-01 | v0.4.1-beta | Licenza MIT (inclusi i metadati dei pacchetti) |
| 2026-10-01 | v0.4.2-beta | Fix: gli account Claude aziendali leggono il nuovo oggetto `spend` (#6) |
| 2026-10-01 | v0.4.3-beta | Copilot: fallback sul 400 del billing, snapshot del billing a token (`credits_used`), messaggio chiaro per i seat gestiti da un'enterprise (#7) |
| 2026-10-01 | v0.4.4-beta | Copilot: dominio GitHub per account — i seat aziendali su un tenant `<tenant>.ghe.com` letti con un PAT del tenant |
| 2026-10-01 | v0.4.5-beta | Copilot: lo scope personale legge prima le quote interne (billing report come fallback), OAuth non più sperimentale; tooltip di Settings non più tagliati |
| 2026-10-01 | v0.4.6-beta | Orario di lavoro per account (dentro il dettaglio di ogni account), quello globale ereditato all'aggiornamento; fix: la sincronizzazione Copilot usava github.com invece dell'host `.ghe.com` dell'account |
| 2026-10-01 | v0.4.7-beta | Orario di lavoro come ultima sezione, chiusa, del dettaglio di ogni account, con un riepilogo di una riga |
| 2026-10-01 | v0.4.8-beta | Revisione del pacing: finestre mensili (Claude spend, Copilot) finalmente con pacing, giornata lavorativa dai campioni del giorno, budget di oggi + notifica di ritmo, ritmo recente e proiezione senza tetto, chiavi di giorno locali, data di rinnovo letta dal provider |
| 2026-10-02 | v0.4.9-beta | Verdetto dalla quota rimanente ridistribuita per giornata lavorativa; fix della baseline del primo giorno, dell'attività fantasma e del giorno in corso; colori di avviso legati alla soglia di notifica (#13); bozza "report usage response"; blocco all'avvio risolto (insight locali in un utility process, una lettura/scrittura dello store per refresh), stato di caricamento di Settings |
| 2026-10-02 | v0.4.10-beta | `extra_usage` di Claude letto come budget mensile (deduplicato rispetto a `spend` a importi uguali), valori sensati su quote quasi inutilizzate, un solo report diagnostico per tutti gli account in Settings → Diagnostica, dati di test solo sintetici |
| 2026-10-02 | v0.4.11-beta | File di report diagnostico con conferma esplicita (id oscurati, log buffer), finestre a ore mobili lette in ore, il verdetto vede il ritmo attuale, target del gauge sulle ore lavorative con l'orario disattivato, finestra a rischio mostrata per prima; Settings: tooltip informativi, campi bloccati visibili, piano/scope Claude rimossi; insight locali in una sezione propria |
| 2026-10-02 | v0.4.12-beta | Report diagnostico: sezione `system` (fuso orario, schermi, memoria/CPU dell'app, tempi), tenute solo le date di reset/tempi; quota manuale Copilot solo per lo scope personale, consumo arrotondato; build di test locali (`npm run package:test`) e build di test in CI senza release. Prima release segnata come "latest" su GitHub |
| 2026-10-07 | v0.4.13-beta | Valore assoluto sotto la percentuale per le finestre a conteggio con un totale (crediti AI di Copilot, credito extra di Claude in USD; #14, #18, #21); intervallo di refresh configurabile (#15); dipendenze aggiornate, Electron 31 → 44 (#19); pacchetti senza i binari nativi del Claude Agent SDK, .deb da 196 a 97 MB (#34). Da qui in poi il lavoro entra con PR e cross-review Claude/Copilot |
| 2026-10-09 | v0.4.14-beta | Revisione reattiva del pacing: refresh adattivo (5 min dopo un aumento), ritmo istantaneo su 1h, budget mobile nel grafico, layout del widget più leggero, README solo per gli utenti (#38, #39, #40, #41); colori di streak e barre coerenti con il budget (#42); grafico: slot di oggi evidenziato, barre della quota più sottili (#43); fix: la risposta del piano Free non apre più un report di drift, il widget mostra "Free plan" (#44, #45) |
| 2026-10-18 | v0.4.15-beta | Provider Codex: login ChatGPT in una partition per account, consumo dalla sessione web (finestre di 5 ore e settimanali), Settings, etichette del widget, diagnostica (#82, #83, #86-#90); tooltip del tray con il consumo di ogni account (#33); metadati AppStream e nome leggibile per il .deb Linux (#10); contratto IPC condiviso (#22); footprint con solo il tray misurato su Linux (#27) |
| 2026-10-22 | v0.4.16-beta | Vista compatta del widget: solo percentuale e gauge istantaneo, interruttore nella title bar (#60); fix del pacing: consumo di oggi rispetto alla baseline con la stessa precisione, reset solo su un vero calo (#64); account Codex senza l'inutile giorno di rinnovo manuale (#95); pacchetti più leggeri, solo le locale Chromium en/it e senza l'Anthropic SDK inutilizzato (#35); accelerazione hardware spenta, PSS con solo il tray da ~378 a ~295 MB su Linux (#99); CI con lint + test su ogni PR verso `next`, i tag rc non pubblicano mai (#97, #100); modello di pacing scritto in docs/PACING.md (#74) |
| 2026-10-24 | v0.4.17-beta | Badge del consumo sull'icona del tray con vista Auto/Manuale condivisa con il pannello e allarme critico (#33, #122); animazioni opzionali della finestra: pulsazione d'allarme, odometro, bordo neon durante il refresh (#119); frecce animate di spinta/rallentamento sulla barra istantanea, verso il target (#66, #125); bagliore e lampeggio sui valori rossi (#125); sezioni richiudibili animate e passaggio compatto/completo, etichetta compatta (#121); giorno di rinnovo 29-31 riportato all'ultimo giorno dei mesi più corti (#111); i test proteggono il contratto IPC e il collegamento dei canali (#71) |
| 2026-10-25 | v0.4.18-beta | Hotfix: niente più sign-in su claude.ai e sessioni salvate cancellate, perché Anthropic vieta alle app di terze parti di salvare i token di sessione di claude.ai; gli account Claude tengono gli insight locali, le quote tornano con il core Go (#140, #139) |
| 2026-11-01 | v0.5.0-beta | Rinominato AIpermiler: migrazioni di userData e keyring, aggiornamento in place dell'installer Windows e del .deb, repository rinominato, board pubblica della roadmap (#9, #200, #201, #48); CLI del core Go con contratto JSON versionato, inclusa nei pacchetti, legge Codex (`codex app-server`, nessun cookie di chatgpt.com) e Copilot (token nel keyring del sistema) (#145, #159, #26, #148, #149, #177, #178, #179); spike PTY di Claude su Linux, Windows, macOS (#141, #183); il badge del tray scorre tutti gli allarmi (#131), skin piene con title bar visibile e scrollbar stilizzata (#133), Electron 45 (#136). Pacchetto macOS non ancora verificato (#212) |
| 2026-11-07 | v0.6.0-beta | Le quote Claude tornano con il core Go: `claude /usage` pilotato in un PTY (Linux, Windows con ConPTY e un job object) con il sign-in di Claude Code dell'utente, quote lette dalla status line (#147, #219-#221, #223, #228, #229), mostrate nell'app (#180); rimosse le migrazioni IA Hypermiler → AIpermiler, chi aggiorna da ≤ v0.4.x passa dalla v0.5.0 (#204); main process impacchettato con esbuild (#36); Dependabot per GitHub Actions e moduli Go (#208); fix dai test di release (#242). macOS non verificato, spostato alla v0.7.0 (#212) |
| 2026-11-10 | v0.6.1-beta | Claude su un piano Enterprise fatturato a usage credits: nessun falso format drift (#249, #253), il blocco Usage credits di `/usage` mostrato come finestra `spend` come nella v0.4.x (#255, #257); le firme delle bozze di format drift scadono dopo 24 ore (#259); script di migrazione per chi aggiorna da IA Hypermiler v0.4.x saltando la v0.5.0 (#260) |
| 2026-11-11 | v0.6.2-beta | La probe di Claude aspetta status line, eco e pannello `/usage` entro un'unica scadenza; un `claude` bloccato è un timeout, non un format drift, e un account in errore non sembra più aggiornato nel widget (#266); pulsazione d'allarme più morbida sui valori rossi, leggibile sulla skin chiara (#130); `<release>` AppStream aggiunto al cambio di versione e validato in CI (#206) |
| 2026-11-16 | v0.6.3-beta | Core Go: pacchetti di pacing `quotaperiod`, `history` e `pace` (periodo e unità lavorative, history con un solo scrittore, usato/rimanente, ideale, efficienza, ritmo misto, proiezione, autonomia), non ancora collegati all'app (#161, #162, #273, #274) |
| 2026-11-19 | v0.6.4-beta | Core Go: il pacchetto `pace` aggiunge il ritmo istantaneo, il tetto, il target e la posizione del gauge, ancora non collegati all'app (#275) |
| 2026-11-23 | v0.6.5-beta | Insight locali di Claude contati dal core Go dai file di sessione di Claude Code, token di output non più contati 2–2,5 volte, Agent SDK rimosso (#298, #299, #301); core Go: file di store con un solo scrittore e scritture sicure ai crash (#295), outlook del pacing (#164), servizio sempre attivo `serve` con lock, API loopback, `api.json`, ciclo di refresh, endpoint usage/refresh/raw e `service stop`, non ancora usato dall'app (#247, #283, #248, #286; verifiche su Windows 11 #292); script di migrazione allo store del core (#311); controllo di copertura di PACING.md (#276); avvisi Dependabot risolti (#216) |
| 2026-11-23 | v0.6.6-beta | Pacchetto Windows della v0.6.5-beta: un test dello script di migrazione si aspettava separatori di percorso Linux sul runner Windows, quindi quella build non aveva pubblicato il pacchetto Windows; test corretto, stessa app (#311) |
| 2026-11-28 | v0.6.7-beta | L'app legge consumi, impostazioni, sign-in Copilot, history e pacing dal servizio sempre attivo, con la CLI come ripiego quando non gira (#181, #182, #284, #285, #326, #336-#341); pacing calcolato dal core Go e mostrato in widget, tray e notifiche: snapshot, consigli, insight locali (#165, #166, #322, #324, #325, #348, #349); le frecce del gauge seguono la tendenza istantanea (#132, #303, #304), l'etichetta distingue il target dal limite (#72), nessun tip su una quota esaurita (#73), le finestre mobili di 7 giorni tengono i limiti esatti e il ritmo recente (#78); parità con budget.ts su storie reali (#323) |
| 2026-11-29 | v0.6.8-beta | Fix dai test della 0.6.7: il core parte al login come servizio per utente, `service install/uninstall/start/status/autostart` (unit systemd utente, agent launchd, chiave Run di Windows) (#371); sezione Settings → Servizio e banner con azioni quando non gira, l'AppImage fa girare il suo core solo mentre è aperta (#372); pacchetti Linux divisi in app e `aipermiler-core` nel `PATH`, così `aipermiler serve` non apre più l'app (#373); i tip mostrano i testi invece dei segnaposto e i giorni al reset in giorni interi (#376) |
| 2026-11-29 | v0.6.9-beta | Hotfix: un unico `.deb` Linux completo con app e core, che registra il servizio anche sopra la 0.6.7 e la coppia della 0.6.8; il `.deb` del solo core rinominato, così l'aggiornamento in-app (0.6.7 compresa) propone quello completo (#386) |
| 2026-12-01 | v0.6.10-beta | Installer Windows con componenti (#374): core, app e riga di comando, per utente senza diritti di amministratore; il core in `%LOCALAPPDATA%\Programs\aipermiler-core`, avviato al logon e fermato prima di un aggiornamento; l'app non lo include più. `.pkg` macOS con il core in `/usr/local/bin` e l'app (#375, mai provato su un Mac reale). Fix: Claude su un piano a usage credits torna leggibile quando il reset cade in un altro anno: il pannello `/usage` allora riporta l'anno, che il core non leggeva, e ogni account così era un format drift dal 1° dicembre (#394) |
| 2026-12-06 | v0.7.0-beta | Core autonomo in Go con la UI Electron come client (#139): il servizio sempre attivo è l'unico a leggere i provider, il pacing e la history, l'app mostra il suo snapshot (#151, #152); indicatori basati sul ritmo (#63): colori di ritmo a due lati sul valore principale, sulla proiezione e sul badge del tray con un indicatore dell'ideale (#65), percentuale di ritmo e costanza simmetrica al posto di indice di efficienza e stelle (#67), notifiche di ritmo Off / Solo eccesso / Tutte e un ultimo avviso al 98% (#68, #361); provider z.ai GLM Coding Plan (#393, #390-#392); macOS su Apple Silicon verificato su un runner GitHub e su un Mac reale (#174, #409): icona della barra dei menu a 18 punti (#410), Codex e Claude Code trovati sotto i gestori di versioni di Node (#411) e Codex dentro ChatGPT.app (#417), installazione da Terminale del `.pkg` non firmato (#418); etichetta della finestra Codex di 30 giorni (#414). Aperti nella v0.8.0: Keychain di Claude su un Mac reale (#193), controllo aggiornamenti end to end (#212), firma del codice Windows (#11) |
| 2026-12-08 | v0.7.1-beta | Fix di pacing (#438, ricerca #442): un uso in un giorno di riposo aggiunge tempo di lavoro trascorso invece di gonfiare il ritmo, e la parte di oggi nelle finestre a giorni contati misura l'arco attivo con il minimo di 2 h invece della frazione di calendario (#443, #444); i nuovi account partono con l'orario di lavoro disabilitato, e la tabella degli account mostra il riassunto dell'orario sotto ogni nome (#440, #441); la Pace non prende colore d'allarme mentre la stima è preliminare, come la Proiezione (#437); documentazione riscritta secondo la skill docs-layout: README per i nuovi utenti, guide INSTALLATION e USAGE, storia spostata da AGENTS.md a EVOLUTION.md, tabella italiana delle impostazioni nominata come nella UI (#432); Keychain di Claude letto dall'agente launchd del core sulla VM macOS Intel, che chiude il follow-up dello spike (#193) |
| 2026-12-20 | v0.7.2-beta | Correzioni e pulizia: il lampeggio d'allarme anima solo l'opacità su copie già disegnate dei valori rossi, stesso aspetto con una frazione della CPU (#447); le impostazioni di Electron in un file JSON in chiaro leggibile solo dal proprietario al posto di electron-store, il vecchio file cifrato letto una volta (#463); il grafico giornaliero e il budget di oggi pesano i giorni parziali delle finestre a giorni mobili (#329); l'arresto del servizio aspetta un login Copilot in corso (#364); su Linux la finestra è legata alla sua voce di avvio, che ha un'icona in ogni dimensione (#205, #455); cifre della proiezione uguali su arm64 (#368); rimossi il pacing TypeScript e il controllo di parità TS↔Go (#369, #467, #468); una sola ricerca dei binari per Codex e Claude Code (#416); TypeScript 6 (#80); USAGE si apre con le immagini annotate del widget e del tray (#434, #435, #436) |

### Lezioni imparate

Scritte mentre il progetto cresceva; alcune descrivono codice che non esiste più. Quelle ancora valide sono regole in `AGENTS.md`.

- **User-Agent del login Codex** (storico: il login su chatgpt.com è stato rimosso in #178): Google rifiuta il login incorporato quando uno User-Agent riscritto contraddice i client hints. Mai cambiare lo UA della finestra di login Codex o della sua partition.
- **Autenticazione del consumo ChatGPT** (storico, #178): i soli cookie ricevono 401 su `wham/usage`; serve il Bearer di `/api/auth/session`. Node `fetch` funziona con i cookie della partition + UA (probe #86, docs/RESEARCH.md §6); `session.fetch` è il ripiego.
- **Merge superficiale di electron-store**: i nuovi campi annidati erano `undefined` sugli store esistenti → risolto da `store/normalize.ts`.
- **SDK solo ESM in un main process CommonJS**: `require()` e perfino un `import()` compilato da TS falliscono con ERR_REQUIRE_ESM dentro Electron → `new Function('s', 'return import(s)')` in `services/claudeLocalSessions.ts` (storico: l'SDK e quel file sono usciti in #299).
- **claude.ai dietro Cloudflare**: il solo `sessionKey` riceve una challenge 403; servono l'intero header dei cookie (compreso `cf_clearance`) + uno User-Agent da browser. I nomi dei campi di consumo sono offuscati e cambiano → le finestre si riconoscono dalla forma del valore.
- **Controllare i termini del provider, non solo se funziona**: la cattura della sessione di claude.ai ha funzionato per mesi, ma Anthropic vieta alle app di terze parti di raccogliere o salvare i token di sessione di claude.ai. Rimossa in #140 (sessioni salvate cancellate all'avvio); prima di aggiungere una fonte, leggere la policy del provider sull'accesso di terze parti.
- **Seat Copilot aziendali**: il seat può stare su un tenant GitHub Enterprise Cloud con data residency (`<tenant>.ghe.com`, API su `api.<tenant>.ghe.com`), non su github.com — lì `copilot_internal/user` ha `quota_snapshots` del billing a token (`credits_used`, `entitlement`), letti con le regole di VS Code. Un account github.com collegato a un'enterprise (`access_type_sku: enterprise_managed`) non ha alcun dato → `CopilotUsageUnavailableError`, non un drift. Ogni account Copilot ha un `host` validato (`services/githubHost.ts`): il token va solo a github.com o a un tenant `.ghe.com`.
- **Il logout riusava la sessione**: i cookie stavano in `session.defaultSession` → una partition per account Claude, svuotata alla disconnessione, alla rimozione e prima del login.
- **`[hidden]` contro il `display` dell'autore**: una classe con `display:flex` vince su `hidden` → `[hidden] { display: none !important }` globale.
- **`build/` nel .gitignore**: è la cartella delle risorse di electron-builder; le icone non erano mai state committate (corretto — verificare l'icona nei pacchetti alla prossima release).
- **I parametri opzionali con un default "sicuro" nascondono errori di collegamento**: l'host Copilot era opzionale (default github.com) e `main/providers.ts` non lo passava mai, così la v0.4.4/0.4.5 mandava i token del tenant a api.github.com (401). `CopilotCredentials.host` e `resolveUsername(token, host)` ora sono obbligatori, così il compilatore segnala un host mancante.
- **I tag di release** devono iniziare con `v` perché la CI parta.
- **`periodLength: null` disattivava il pacing in silenzio**: la finestra `spend` di Claude aziendale e ogni finestra Copilot lo avevano, quindi efficienza/proiezione/autonomia/verdetto/tip erano sempre vuoti lì (notato solo dopo un primo giorno di uso intenso senza avvisi). Le finestre del ciclo di fatturazione note come mensili dichiarano `periodLength: 1` (mesi). Inoltre: il giorno corrente si contava solo a giorno finito, quindi il primo giorno di un periodo aveva 0 unità trascorse.
- **Il lavoro sincrono sul main process bloccava l'app** (Settings vuota per secondi alla prima apertura): lo store cifrato rilegge e decifra l'intero file a ogni `get` e lo riscrive a ogni `set`, e la scansione locale di Claude Code analizzava fino a 300 file di sessione nel processo. Un refresh ora legge la history una volta e la scrive una volta (`HistoryDraft` in `main.ts`), i refresh non si sovrappongono (al massimo uno in coda) e la scansione gira fuori dal main process, mostrando intanto la cache vecchia (un utility process di Electron fino a #299, poi il core Go).
- **Chiavi di giorno UTC**: `toISOString().slice(0, 10)` è il giorno UTC, `new Date('YYYY-MM-DD')` è la mezzanotte UTC — entrambe sbagliate per le giornate lavorative locali → `localDateKey`/`parseDateKey`.
- **Una dipendenza sopravvissuta al suo compito** (#463): electron-store continuava a cifrare le impostazioni di Electron con una chiave scritta nel repository, molto dopo che l'ultimo segreto era passato al keyring dell'OS. La sua major successiva (conf 15) non riusciva nemmeno ad aprire circa 1 su 300 dei file scritti da lei stessa → sostituito da un file JSON in chiaro, solo per il proprietario (`store/fileStore.ts`). Prima di aggiornare una dipendenza, chiediti cosa fa ancora per l'app.

## Aggiornamento (2026-12-06): a che punto sono le direzioni alla v0.7.0

- **1 e 4** (staccarsi dalla vista del provider, valore per token): indice di efficienza e stelle hanno lasciato il posto alla percentuale di ritmo e a una costanza simmetrica (HYP#67); il valore per token resta per gli account Claude con gli insight locali.
- **2** (dati separati dalla UI, API interna): fatto. Il servizio sempre attivo del core Go legge i provider, tiene la history e calcola il pacing; l'app Electron mostra il suo snapshot tramite l'API loopback (#139, docs/CORE-CLI.it.md).
- **3** (più provider): Codex (`codex app-server`) e lo z.ai GLM Coding Plan (#390) sono letti dal core accanto a Claude e Copilot.
- **5** (costo in risorse di Electron): il lavoro è passato al core, che gira senza Electron; l'impronta dell'app non è stata più misurata dopo #99.

## Aggiornamento (2027-01-01): la finestra del widget viene distrutta alla chiusura (#138)

- **Vita della finestra**: ogni chiusura (il pulsante chiudi del widget, il toggle del tray, una scorciatoia del SO come Alt+F4/Cmd+W) distrugge la `BrowserWindow`; ogni apertura (click sul tray, voce di menu, `activate` del dock su macOS, click su una notifica di ritmo, una nuova istanza che parte) la crea di nuovo se manca, con posizione, dimensione, skin, stato compatto e always-on-top salvati. Il ciclo di vita è in `main/widgetWindow.ts` (`WidgetWindowManager`); l'app resta nel tray (docs/ARCHITECTURE.it.md §2). Un widget riaperto preleva subito l'ultimo snapshot tramite `usage:get` e non chiede letture ai provider, con l'account, la finestra e le sezioni chiuse che aveva; il poll del cursore gira solo se una finestra esiste; una scrittura dei bounds in attesa viene eseguita alla chiusura, così l'ultima posizione non va persa; un cambio skin ricostruisce la finestra solo se è aperta.
- **Misurato su Linux** (Xvfb, rendering software, `electron --no-sandbox`, build di sviluppo, il vero servizio del core Go in esecuzione con un account di test, 20 cicli apri/chiudi guidati dagli stessi entry point della UI — IPC `window:close` e i percorsi di apertura — poi 75 s di riposo a finestra chiusa; PSS = somma di `smaps_rollup` Pss sul pid principale e tutti i suoi discendenti; 3 esecuzioni per build, stessi flag; valori grezzi, nessuna esecuzione fallita):
  - finestra nascosta (prima del cambiamento): **237402, 238345, 236381 kB** (media 238043 kB ≈ 232,5 MiB; 6 processi, 1 processo renderer ancora vivo)
  - finestra distrutta (dopo): **201004, 200926, 200743 kB** (media 200891 kB ≈ 196,2 MiB; 5 processi, 0 renderer)
  - delta ≈ **−37,2 MB di PSS (−15,6%)**: il processo renderer nascosto. Tempo di riapertura dalla richiesta di show: 16–17 ms fino a `show`, 42–46 ms fino a `ready-to-show`, 47–53 ms fino a `did-finish-load` (prima: 0–8 ms fino a `show`, pagina già caricata). Processi renderer dopo ognuna delle 20 chiusure: **0** (distrutta) contro **1** (nascosta). Il poll al minuto ha letto il servizio senza alcuna finestra aperta: GET loopback `health` + `accounts/<id>/snapshot` a circa 57 s dall'inizio del riposo a finestra chiusa, con 0 finestre.
  - Sotto la regola dei ~250 MB su Linux, ma il rendering software sotto Xvfb pesa meno di un desktop vero (~295 MB dopo #99): il confronto vale tra le due build, non con quel valore. I −37 MB rientrano nei 30-55 MB stimati in precedenza.
  - **Windows e macOS non sono stati misurati qui** — solo Linux sotto Xvfb.
