🌐 [English](DEVELOPMENT.md) | **Italiano**

# Sviluppo

> Come compilare AIpermiler dai sorgenti, testarlo e creare i pacchetti. Per cosa fa l'app vedi il [README](../README.it.md); per come leggerla, [USAGE.it.md](USAGE.it.md).

## Requisiti

- Node.js 22 LTS o superiore
- npm
- Go (versione in `gocore/go.mod`) per compilare la CLI del core inclusa da `npm start` e dai pacchetti; non serve per `npm test`

## Avvio dai sorgenti

```bash
git clone https://github.com/suppressio/aipermiler.git
cd aipermiler
npm install
npm start
```

`npm start` compila TypeScript (main process + renderer), compila il core Go in `core-bin/` (`scripts/build-core.js`) e avvia Electron. Per usare un core compilato altrove imposta `AIPERMILER_CORE_BIN` al suo percorso assoluto: `npm start` salta la build Go e l'app esegue quel binario. Impostazioni → Diagnostica mostra la versione del core, o perché non può essere eseguito. Al primo avvio non ci sono account: apri le Impostazioni e aggiungine uno.

L'esecuzione dai sorgenti usa la stessa cartella userData dell'app installata, quindi legge e scrive le impostazioni dell'app installata. Per lasciare intatta una copia installata, avvia con un'altra cartella di configurazione, per esempio `XDG_CONFIG_HOME=$(mktemp -d) npm start` su Linux.

## Build, lint e test

```bash
npm run build      # TypeScript (main + renderer) + asset statici in dist/
npm run lint       # ESLint con regole basate sui tipi (deve restare a zero segnalazioni)
npm run typecheck  # tsc --noEmit su ogni progetto TypeScript
npm test           # build + test unitari (runner integrato node:test)
npm run coverage   # test con la coverage integrata di Node
```

- I **test unitari** girano sempre e non toccano mai la rete (`fetch` e l'SDK sono simulati). I dati di test sono solo sintetici.
- **Nessun test di integrazione** da #179: le letture dei provider sono passate al core Go, i cui adapter sono testati contro dei finti (`httptest`, un finto `codex app-server`). Gli account reali si verificano a mano con il binario del core (`aipermiler-core usage <provider>`, vedi [CORE-CLI](CORE-CLI.it.md)), mai con credenziali incollate in chat o nei commit.

### Immagini di USAGE

```bash
npm run docs:images
```

Rigenera `docs/screenshots/usage-widget-{en,it}.png` e `usage-tray-{en,it}.png`: il widget e il badge del tray con un'etichetta accanto a ogni elemento e una linea che lo indica. Il widget è il renderer compilato con un preload finto e dati sintetici (`scripts/docs-images/synthetic.js`, dalle fixture del contratto `service/snapshot.json` e, per l'account Claude mostrato, `service/snapshot-overpace.json`, fuori ritmo perché compaia ogni indicatore): lo script non legge mai il tuo store né i tuoi account. Le etichette stanno in `scripts/docs-images/callouts.en.json` e `callouts.it.json` (nome, testo, selettore CSS dell'elemento, lato, e `"anchor": "below"` per raggiungere da sotto un pulsante tra altri pulsanti); ogni linea punta all'elemento trovato dal selettore, quindi dopo una modifica al widget rilancia lo script e committa le immagini. Non gira in CI. Su un Linux senza display lancia `npm run build`, poi `xvfb-run -a npx electron --no-sandbox scripts/docs-images/main.js`.

## Controlli del core Go

Il core Go sta in `gocore/` (modulo a sé, `go.mod` fissa la versione di Go; i pacchetti ne includono il binario, vedi *Packaging*). Servono Go 1.26+ e [golangci-lint](https://golangci-lint.run/) v2. Da `gocore/`:

```bash
gofmt -l .           # non deve stampare nulla
go vet ./...
go test -race ./...
golangci-lint run    # config rigorosa in .golangci.yml, include le regole di import di depguard
```

Il job `go-checks` in `.github/workflows/ci.yml` esegue gli stessi controlli su ogni PR verso `next` e la fa fallire come `lint-test`. Dopo i test, lo step `cross-compile` compila `./cmd/aipermiler` per Linux amd64/arm64, Windows amd64 e macOS arm64/amd64 con `CGO_ENABLED=0`, `-trimpath` e `-ldflags "-s -w"`, stampando ogni dimensione da una directory temporanea. Le regole di import (quale pacchetto può importare quale) sono la sezione `depguard` di `gocore/.golangci.yml`; una violazione è un errore di lint.

Copertura del pacing (#276): `go run ./cmd/pacingcheck` (da `gocore/`) estrae ogni id di `docs/PACING.md` (righe di tabella e definizioni in grassetto: T-, A-, G-, B-, E…, D-3.x, I-n, …) e fallisce indicando gli id che nessun file `*_test.go` o `testdata` sotto `internal/pacing/` cita, e le voci del §9 senza `— fixed (#n)` o `— intended: motivo` dopo il testo. Fallisce anche quando non trova nessun id o nessuna voce del §9, così un cambio di formato non passa mai per copertura. Un id volutamente senza test va in `gocore/pacing-allowlist.txt` come `ID motivo`; anche una voce per un id coperto, o assente dal documento, fa fallire. Lo step di CI blocca ogni PR (#325).

Parità del pacing (#325): `npm run build && npm run parity:pacing` esegue `budget.ts` (tramite `computeAccountSnapshot` di `core/usage.ts`) e i pacchetti Go (`go run ./cmd/pacingparity`, da `gocore/`) sugli stessi scenari, `scripts/pacing-parity/scenarios/*.json` (una lettura di un account, la storia delle sue finestre, le impostazioni; solo dati sintetici), e ne confronta le letture: proiezione, autonomia, budget di oggi, ridistribuzione, outlook orario, ritmo istantaneo e sostenibile, valutazione, verdetto, grafico, statistiche e la storia dopo la lettura. Un valore TypeScript conta come uguale quando è il valore Go arrotondato come TypeScript arrotonda quel campo (`PRECISION` nello script: 0,1 o 0,01, da `budget.ts`; I-4: i pacchetti Go tengono valori esatti); un campo che lì non compare si confronta esatto. Il formato degli scenari lo controlla il lato Go, che gira per primo: uno `schedule` con `hoursPerDay`, pesi dei giorni solo 1, 0,5 o 0 (gli unici che TypeScript conosce), `renewalDay` 1-31 e `chartDays` 7 o 30 (default 1 e 7 su entrambi i lati), `readAt` non dopo `now`. Ogni altra differenza va elencata in `expectedDifferences` dello scenario (`{paths, ref}`, il percorso dove la differenza è segnalata, una foglia o un nodo nullo da una parte, confrontato esatto) con la voce del §9 o la riga del §8 di `docs/PACING.md` che la spiega; una non elencata è un errore di porting, un percorso elencato che non differisce più è obsoleto (ogni percorso per conto suo), entrambi fanno fallire il comando (exit 1). Una differenza senza spiegazione nel §9/§8 ottiene una voce propria e nel frattempo si elenca come `porting-error: <cosa> (<voce>)` (segnalata `warn`, exit 0). Per confrontare le storie reali registrate (#323) si passa una cartella di file scenario dello stesso formato, tenuta fuori dal repo: `node scripts/pacing-parity.js ~/storie`. Non è uno step di CI: richiede una build e confronta due implementazioni che #75 sostituisce.

`cmd/aipermiler/main.go` chiama soltanto `internal/cli.Run`: un binario con `usage`, `version` e `help` (funzionano anche `-h`/`--help`). `usage <provider>` supporta testo leggibile e il contratto versionato `--json`; `version --json` riporta build e piattaforma del core. Codex è registrato (#148); Copilot segue in #149; `serve` avvia il servizio sempre attivo (#247, `internal/service`: lock di istanza singola, API su loopback, `api.json`; [CORE-CLI](CORE-CLI.it.md#servizio)), con il refresh loop (#283) gli endpoint usage, refresh e raw (#248) e quelli delle impostazioni (#284); le azioni Copilot sono il resto di #31. Gli exit code sono 0 per successo (anche con dati stale), 1 per errori dei provider, 2 per argomenti non validi e 3 per `serve` che trova già un altro servizio in esecuzione. `internal/usage` contiene modello indipendente dai provider, documenti JSON, codici di errore, diagnostica con sola struttura e rendering testuale; `internal/provider` contiene l'interfaccia dei provider e le factory. Le fixture JSON normative condivise sono in `gocore/contract/v1/`, verificate byte per byte dai test Go e lette dai test del client TypeScript (`main/coreClient.test.ts`). Vedi [CORE-CLI](CORE-CLI.it.md) per il contratto completo e la gestione dei secret.

`internal/codex` contiene discovery del binario nativo, sonda app-server one-shot e mapping delle quote, con fixture sintetiche da schema e test del ciclo di vita del processo (#148). I passi comuni alle discovery di Codex e Claude Code (voci assolute del PATH, prefissi fissi di macOS, cartelle globali di npm, version manager di Node, estensioni degli editor della famiglia VS Code dalla versione più recente) stanno in `internal/bindiscovery` (#416); ogni adapter tiene solo il proprio layout e i propri controlli sul binario. `internal/copilot` è l'adapter Copilot, con i comandi `token`/`login`/`raw` e il loopback OAuth PKCE (#149), testato contro un finto GitHub (`httptest`); `internal/github` contiene gli host ammessi e il client JSON (10 s per chiamata); `internal/secrets` il keyring dell'OS (`github.com/zalando/go-keyring`, una delle due dipendenze dirette del core insieme a `github.com/creack/pty`) e uno store in memoria per i test. Su Linux il keyring è il Secret Service della sessione desktop (GNOME Keyring, KWallet): senza, Copilot segnala `keyring_unavailable`. `internal/glm` è l'adapter GLM (#390): una lettura dell'endpoint quota di z.ai con la chiave del piano dal keyring, i suoi comandi `token`/`raw`, testato contro un finto z.ai (`httptest`); le sue fixture sono le shape reali delle risposte con numeri sintetici.

`internal/buildinfo` contiene l'unica costante `Name` (ora `aipermiler`, in attesa di #9) e la `Version` impostata in compilazione (default `dev`). `internal/config` individua/crea la directory di configurazione, `internal/logging` costruisce il logger e `internal/pacing` contiene il modello puro di pacing. Compilazione e avvio da `gocore/`:

```bash
go build -trimpath -ldflags "-s -w -X github.com/suppressio/aipermiler/gocore/internal/buildinfo.Version=dev" ./cmd/aipermiler
./aipermiler-core version
```

`config.Dir()` unisce `os.UserConfigDir()` e `buildinfo.Name`; `config.Ensure()` la crea con permessi `0o700` (solo proprietario su Unix), senza scrivere file. `AIPERMILER_CONFIG_DIR` sostituisce la directory per test/sviluppo e deve essere un percorso assoluto quando non vuota. `AIPERMILER_LOG_LEVEL` accetta `debug`, `info`, `warn` o `error`, con default `warn`; un valore non valido ripiega su `warn` ed emette un solo warning. I log vanno su stderr; stdout è riservato all'output dei comandi e al contratto JSON (#26). Help/version non creano la directory di configurazione. Le misure delle risorse sono in [EVOLUTION](EVOLUTION.it.md#aggiornamento-2026-10-31-budget-di-risorse-del-core-go-145).

## Packaging

```bash
npm run package       # installer per la piattaforma corrente in release/
npm run package:test  # build di prova locale: lint + test, poi i .deb Linux, il tarball del core e i pacchetti Windows in release/test/
```

- I pacchetti contengono la CLI del core Go: `npm run build:core` (`scripts/build-core.js`, senza cgo, versione da `package.json` o `AIPERMILER_CORE_VERSION`; `--target win32-x64` e simili per la cross-compilazione) scrive `core-bin/aipermiler-core[.exe]` (su Windows anche `aipermiler-core-service.exe`, lo stesso core senza finestra console, che l'avvio all'accesso esegue: #371), e `extraResources` di electron-builder lo copia in `<resources>/core/`. L'app lo esegue con `execFile` (`main/coreClient.ts`, vedi [CORE-CLI](CORE-CLI.it.md)). `core-bin/` contiene la build di un solo target alla volta (viene svuotata prima), così un core Linux non finisce mai in un pacchetto Windows.
- Installer Windows (#374, decisione 8 su #152, scelta B su #374): uno script NSIS personalizzato, `build/windows/installer.nsi` (`nsis.script`, guidato, per utente, inglese e italiano), con tre componenti: il core (obbligatorio: `aipermiler-core.exe` e la sua build senza finestra in `%LOCALAPPDATA%\Programs\aipermiler-core`, `service stop` di ogni core acceso prima di sostituirlo, compreso quello 0.6.x nella vecchia cartella dell'app, poi `service install` dalla cartella del core), l'app (`%LOCALAPPDATA%\Programs\AIpermiler`; un'installazione 0.6.x viene prima rimossa dal suo stesso programma di disinstallazione) e la riga di comando (la cartella del core nel `PATH` dell'utente). Il programma di disinstallazione è scritto accanto al core (sempre installato) e ha gli stessi componenti: togliendo la spunta al core si rimuove solo l'app; rimuovere il core rimuove anche l'app (senza non funziona). Uso silenzioso: `/S` con `--no-app`, `--no-path`; la disinstallazione `/S --keep-core`. Lo script non legge mai i flag delle sezioni a runtime: il makensis per Linux di electron-builder (NSIS 3.0.4) li sbaglia (`SectionGetFlags` non restituisce nulla, `UnselectSection` salta altre sezioni), quindi ogni sezione annota di essere stata eseguita. Il pacchetto `win` dell'app non include più il core (`extraResources` vale per piattaforma: solo Linux e macOS), e l'app usa quello installato. Con uno script personalizzato electron-builder non costruisce un programma di disinstallazione separato, quindi Wine non serve: `makensis` compila l'installer su Linux, e il job di CI `windows-installer` lo fa a ogni PR, compresi gli aggiornamenti di electron-builder di Dependabot. Provato su una VM Windows 11 come utente standard: aggiornamento dall'installer 0.6.7 con il suo core acceso, disinstallazione della sola app (il core resta acceso), reinstallazione (core fermato, sostituito, riavviato), disinstallazione completa (nessuna cartella, voce del `PATH`, chiave Run o processo rimasti, dati conservati), installazione del solo core, avvio all'accesso, l'app che trova il core installato.
- Installer macOS (#375): lo stesso schema dei pacchetti Linux e dell'installer Windows (il core in un posto fisso nel `PATH`, registrato dall'installer per l'utente che installa, l'app facoltativa e separata). `scripts/package-mac.js` fa costruire a electron-builder solo il bundle dell'app (`--mac dir`, senza core dentro), poi `scripts/build-mac-package.js` lo unisce al core in un solo `.pkg` (`pkgbuild` per componente, `productbuild` con una distribution che offre il core, obbligatorio, e l'app, selezionata): `/usr/local/bin/aipermiler-core` con lo script postinstall `build/macos/core-scripts/postinstall` (`service install` per l'utente alla console, `launchctl asuser`; in un aggiornamento ogni utente collegato con l'agent riceve di nuovo `service install`, che ricarica l'agent sul binario nuovo) e `AIpermiler.app` in `/Applications` (plist del componente: non rilocabile, aggiornamento sul posto). Il workflow di release carica il `.pkg` nella release. I pezzi e il postinstall sono testati con comandi finti (`tests/macPackage.test.ts`); **il pacchetto non è ancora stato provato su un Mac vero** (#375).
- `npm run package`: build + core + `scripts/package.js` → `.dmg` su macOS, `.exe`/NSIS su Windows (electron-builder), in `release/`. Su Linux `scripts/package-linux.js` (#373, #386, decisioni 7 e 9 riviste su #152): l'AppImage con il suo core incluso; il `.deb` **completo**, `aipermiler_<versione>_<arch>.deb`: il `.deb` dell'app di electron-builder senza core incluso (electron-builder gira una volta per target, perché `extraResources` vale per piattaforma), ricostruito da `buildCompleteDeb` (`scripts/build-core-package.js`, `dpkg-deb -R`/`--build`) con `/usr/bin/aipermiler-core` e la unit utente di systemd `build/linux/aipermiler-core.service` (un test Go la tiene uguale a quella che scrive `service install`), `Provides`/`Conflicts`/`Replaces: aipermiler-core`, postinst = quello di electron-builder e poi quello del core, prerm = quello del core, postrm = quello di electron-builder; il `.deb` **del solo core**, `aipermiler-core-<versione>-linux-<arch>.deb` (senza `_<arch>.deb` nel nome, così l'aggiornamento dall'app 0.6.7, che prende il primo `*_amd64.deb`, scarica quello completo), e il tarball del core. Gli script del maintainer in `build/linux/core-deb/`: postinst esegue `service install` per l'utente che installa (`SUDO_USER` o `PKEXEC_UID`, tramite `runuser`) alla prima installazione e all'aggiornamento da una versione precedente a `FIRST_SERVICE_VERSION` (il `.deb` completo ci mette la prima release completa: sopra il tutto-in-uno 0.6.7 o il pacchetto della sola app 0.6.8 non c'era un servizio suo), altrimenti `try-restart` per ogni utente collegato; prerm alla rimozione ferma e disabilita la unit del pacchetto, la unit propria di un utente resta. Il workflow di release carica i `.deb` e il tarball accanto all'AppImage. Provato in un container Debian con systemd: vedi #386.
- Bundle del processo principale (#36): l'hook `beforePack` di electron-builder (`scripts/bundle-main.js`) sostituisce `dist/main.js` e `dist/preload.js` con bundle esbuild (CommonJS, `node24` per Electron 45), e `build.files` impacchetta solo quei due file e `dist/renderer/`. `date-fns` e le sue dipendenze stanno nei bundle, quindi è una dipendenza di sviluppo; l'app non ha dipendenze di runtime da quando l'Agent SDK ne è uscito (#299). I percorsi di renderer e preload vengono da `main/appDir.ts` (la cartella dell'entry point), mai dal `__dirname` del singolo modulo, che è diverso tra il bundle e l'output tsc semplice usato da `npm start` e dai test. L'asar è passato da 18 MB a 5,6 MB.
- `npm run package:test`: versione `<versione>.dev.<timestamp>` (la stessa per il core), mai pubblicata; il core viene cross-compilato per ogni pacchetto subito prima. L'`.exe` NSIS per Windows richiede Wine (o Windows); senza, uno `.zip` pronto da avviare. È il modo consigliato per provare una modifica su una macchina reale.
- Linux: i centri software leggono i metadati AppStream, non il file `control` del `.deb`. `build/linux/com.suppressio.aipermiler.metainfo.xml` (licenza, autore, descrizione EN + IT, release) viene installato in `/usr/share/metainfo/` dalla configurazione `deb.fpm` in `package.json`; la voce `.desktop` ha `Name=AIpermiler` ed è installata come `com.suppressio.aipermiler.desktop`, l'id del componente AppStream: `desktopName` in `package.json` con `linux.syncDesktopName` dà lo stesso valore al nome del file, all'`app_id` / `WM_CLASS` di Electron e a `StartupWMClass`, così i desktop legano la finestra aperta alla voce del menu, e `<launchable>` nel metainfo nomina quel file (`tests/linuxDesktopEntry.test.ts`). La `<release>` di ogni versione la aggiunge `scripts/sync-metainfo.js` (la esegue `npm version`, oppure `npm run metainfo:sync`); la CI esegue `npm run metainfo:check` e `appstreamcli validate` sul file, quindi una voce mancante o un file non valido fanno fallire la build.

### Build multipiattaforma (GitHub Actions)

`.github/workflows/build.yml` builda in parallelo su macOS, Windows e Linux dallo stesso commit:

- ogni job installa Go e compila il core sul proprio runner, per il proprio sistema e architettura, prima del packaging;
- un tag `v*` pushato (es. `v0.4.0-beta`) → lint, test, pacchetti allegati alla Release GitHub del tag; i tag `-rc` (es. `v0.4.14-beta-rc.1`) sono esclusi;
- un avvio manuale (`gh workflow run build.yml`, o la tab Actions) → build di prova: pacchetti solo come artifact del run (14 giorni), nessuna release, nessuna notifica di aggiornamento.

`.github/workflows/ci.yml` esegue lint e test su Linux per ogni PR verso `next` e ogni push su `next`.

`.github/workflows/macos-checks.yml` (#174, #193, #212) si lancia a mano (`gh workflow run macos-checks.yml`), e su una PR che cambia il workflow o `scripts/macos-checks/`, su un runner Apple Silicon ospitato da GitHub, buttato via a fine job. `scripts/macos-checks/run.sh` installa il `.pkg` costruito lì (service e app compresi), poi Codex (npm, Homebrew, estensione VS Code, app desktop) e Claude Code (installer nativo, npm, Homebrew, estensione VS Code) uno alla volta, poi entrambi con npm sotto nvm, fnm, volta, mise e asdf (#411), e li legge con il core installato dalla shell e da un job launchd. Nessun login: il report (riepilogo del job e artifact) mostra le risposte senza login, da leggere a mano. I controlli che richiedono un login si fanno a mano: il Portachiavi di Claude letto dall'agente launchd del core sulla VM macOS Intel (#193, docs/CLAUDE-USAGE-SOURCE.it.md), le quote Codex su un Mac vero (#174).

I pacchetti non sono firmati: macOS Gatekeeper e Windows SmartScreen mostrano un avviso all'installazione.

---

## Struttura del progetto

```
aipermiler/
├── gocore/                    ← core Go (un solo binario, aipermiler-core): adapter dei provider, pacing, history, servizio sempre attivo, CLI (+ test)
├── main.ts, preload.ts        ← processo principale Electron (collegamenti) + bridge sicuro verso il renderer
├── main/                      ← finestre, tray, notifiche, client della CLI e del servizio del core, rami per provider, i18n del main
├── renderer/                  ← widget e finestra Impostazioni (HTML/CSS/TS vanilla) + i18n dell'interfaccia
├── services/                  ← helper HTTP con timeout, forma delle risposte e cambi di formato, controllo aggiornamenti, validazione dell'host GitHub (+ test)
├── diagnostics/               ← segnalazione dei cambi di formato e file di report diagnostico
├── store/                     ← impostazioni proprie di Electron (file JSON in chiaro, solo per il proprietario), default, normalizzazione, migrazione
├── budget.ts, core/           ← vecchio pacing in TypeScript: qualche helper ancora usato e il lato di riferimento della parità del pacing
├── agents/                    ← agente Claude per i consigli d'uso (stub)
├── types/                     ← tipi TypeScript condivisi e contratto IPC
├── tests/                     ← helper dei test, controllo del contratto IPC, test degli script di migrazione
├── scripts/, build/           ← script di build e pacchettizzazione, risorse dei pacchetti
├── docs/                      ← documentazione, inglese + italiano (anche questo file) + screenshot del README (dati sintetici)
└── README.md, AGENTS.md       ← guida utente, istruzioni per gli agenti di sviluppo (CLAUDE.md importa solo AGENTS.md)
```

Approfondimenti:

- [`ARCHITECTURE.it.md`](ARCHITECTURE.it.md) — modello dati, finestre, indicatori, estensibilità
- [`CORE-CLI.it.md`](CORE-CLI.it.md) — CLI, servizio e contratto JSON del core Go
- [`PACING.it.md`](PACING.it.md) — il modello di pacing: definizioni, casi limite, invarianti, stato, tabelle di esempi
- [`RESEARCH.it.md`](RESEARCH.it.md) — cosa si può leggere davvero dalle API di Claude, Copilot e Codex, e con quali limiti
- [`EVOLUTION.it.md`](EVOLUTION.it.md) — registro datato dei cambiamenti, delle decisioni e delle release del progetto
- [`PLAN.it.md`](PLAN.it.md) — il piano originale giorno per giorno
- [`AGENTS.md`](../AGENTS.md) — istruzioni per gli agenti di sviluppo (in inglese): stack, regole di architettura, flusso di lavoro

## Regole di sicurezza

- `nodeIntegration: false` e `contextIsolation: true` sempre attivi: il renderer non ha mai accesso diretto a Node.js; ogni valore che arriva da lui via IPC viene validato.
- Nessun segreto dei provider nell'app: il token Copilot e la chiave del piano GLM stanno nel keyring dell'OS, gestiti dal core Go (#179, #390); Codex non tiene nulla di segreto e Claude si legge tramite l'accesso a Claude Code dell'utente. Il client secret OAuth di Copilot e la chiave del piano GLM si digitano nelle Impostazioni e passano al servizio del core nel corpo della richiesta (poi al core su stdin, #338, #391), mai salvati dall'app. Nessun segreto arriva al renderer, ai log o al report di diagnosi (`main/serviceCopilot.test.ts`).
- Gli URL aperti nel browser sono costruiti nel main process da prefissi fissi, mai presi dal renderer.

## Stato del progetto

- ✅ Claude, Copilot, Codex e z.ai GLM letti dal core Go: Claude tramite il Claude Code dell'utente (`/usage` in un PTY), Codex tramite `codex app-server`, Copilot (piani personali e licenze aziendali su un tenant `.ghe.com`; una licenza su github.com gestita da un'enterprise non espone dati, vedi `RESEARCH.it.md`) e GLM con un token nel keyring dell'OS
- ✅ Servizio del core sempre attivo: l'unico che legge i provider, tiene la history e calcola il pacing; l'app mostra il suo snapshot, la CLI fa da ripiego quando il servizio non gira
- ✅ Più account, interfaccia italiano/inglese, controllo aggiornamenti, diagnostica dei cambi di formato, report diagnostico
- ✅ Visualizzazioni proprie: consumo giornaliero vs budget mobile, verdetti per finestra, gauge istantaneo, percentuale di ritmo e costanza, valore per token
- ✅ TypeScript severo (`noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, …), ESLint con controllo dei tipi a zero segnalazioni, test unitari su tutti i moduli puri; core Go con lint severo e test
- ✅ CI multipiattaforma che pubblica le pre-release; build di prova locali
- ✅ Contratto IPC condiviso tra main, preload e renderer (`types/ipc.ts`)
- 🟨 Agente consigli (`agents/advisor.ts`) ancora uno stub
- 🟨 Pacchetti non firmati: Gatekeeper e SmartScreen avvisano all'installazione
