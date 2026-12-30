🌐 [English](README.md) | **Italiano**

# AIpermiler

Un piccolo widget sempre in primo piano per Windows, macOS e Linux che mostra quanto in fretta stai usando le quote di **Claude**, **GitHub Copilot**, **Codex** (abbonamento ChatGPT), **GLM** (z.ai GLM Coding Plan) e **Mistral** (piano Pro), e quanto puoi ancora usare oggi perché ogni quota duri fino al rinnovo.

Un servizio in background sul tuo computer legge ogni quota, tiene lo storico e calcola il tuo ritmo sui giorni lavorativi; widget, icona nel tray e notifiche mostrano il risultato.

> **Le quote Claude richiedono Claude Code.** Anthropic non permette alle app di terze parti di accedere a claude.ai né di salvarne la sessione ([Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). L'app legge le quote Claude tramite [Claude Code](https://code.claude.com/docs/en/setup) installato e collegato su questo computer, con il tuo accesso.

<p align="center"><img src="docs/screenshots/widget-it.png" alt="Il widget di AIpermiler con dati di esempio" width="406"></p>

<sub>Dati di esempio, non un account reale.</sub>

- **Claude, Copilot, Codex, GLM e Mistral** in un solo widget, ognuno con le sue quote.
- **I tuoi giorni lavorativi**: ogni account può seguire un suo orario (giornata intera, mezza o libera per ogni giorno della settimana), così i weekend non contano come tempo in cui avresti potuto usare la quota.
- **Un budget per oggi**, ricalcolato ogni mattina da quanto resta.
- **Notifiche** quando al ritmo attuale un limite si esaurisce prima del suo reset, quando è quasi finito, quando il consumo di oggi va molto oltre il budget di oggi, e quando una buona parte di un limite settimanale o mensile resterebbe inutilizzata.
- Interfaccia in italiano e inglese.

> Progetto personale in sviluppo attivo (`v0.x-beta`). Cosa è previsto e in corso: [roadmap](https://github.com/users/suppressio/projects/5).

---

## Installazione

Scarica il file per il tuo sistema dall'**[ultima release](https://github.com/suppressio/aipermiler/releases/latest)**, sotto *Assets*. I pacchetti non sono firmati, quindi il sistema avvisa la prima volta.

**Windows:** avvia `AIpermiler-Setup-<versione>.exe` (SmartScreen: *Ulteriori informazioni* → *Esegui comunque*) e lascia i componenti predefiniti. Non servono diritti di amministratore.

**macOS (solo Apple Silicon):** apri `AIpermiler-<versione>-arm64.pkg`. Se macOS lo blocca, Impostazioni di Sistema → Privacy e sicurezza → *Apri comunque*; su macOS 26, dove può mancare, installa dal Terminale:

```bash
sudo installer -pkg ~/Downloads/AIpermiler-<versione>-arm64.pkg -target /
```

**Debian, Ubuntu:** dalla cartella in cui l'hai scaricato:

```bash
sudo apt install ./aipermiler_*.deb
```

**Altre distribuzioni Linux:** rendi eseguibile `AIpermiler-<versione>.AppImage` (`chmod +x`) e avvialo. L'AppImage fa girare il servizio in background solo mentre l'app è aperta.

**Verifica:** AIpermiler si apre, e Impostazioni → Servizio dice che il servizio è in esecuzione.

**Arrivi dalla v0.6.x?** Avvia una volta lo [script di migrazione](docs/UPGRADE-TO-0.7.it.md) per riavere impostazioni e storico.

Il solo core (per un server), la disinstallazione, l'installazione da script, gli aggiornamenti da versioni vecchie e dove stanno i tuoi dati: [docs/INSTALLATION.it.md](docs/INSTALLATION.it.md).

## Primo avvio

Apri le **Impostazioni** (⚙ nel widget, o dall'icona nel tray) → **Aggiungi account**, e scegli il provider.

### Claude

1. Installa [Claude Code](https://code.claude.com/docs/en/setup) e accedi con il tuo abbonamento Claude (avvia `claude` una volta).
2. Aggiungi un account Claude. Nessuna finestra di login: l'app legge i limiti di 5 ore e 7 giorni tramite il tuo accesso a Claude Code e non salva nessuna sessione di claude.ai.

Ogni lettura apre una breve sessione di Claude Code che chiede solo `/usage` (nessuna richiesta al modello, quindi non consuma la tua quota): ogni 30 minuti di default, ogni 5 minuti mentre il consumo sale. Se Claude Code è installato in un posto insolito, imposta il percorso nell'account (*Programma Claude Code*). Può essere attivo un solo account Claude, perché c'è un solo accesso a Claude Code per computer.

### Codex (ChatGPT)

1. Accedi a Codex su questo computer: la [CLI di Codex](https://developers.openai.com/codex/cli) (`codex login`) o l'estensione Codex di VS Code.
2. Aggiungi un account Codex. Nessuna finestra di login: l'app legge i consumi tramite il tuo accesso a Codex e non salva nessuna sessione di ChatGPT.

Se Codex è installato in un posto insolito, imposta il percorso nell'account (*Programma Codex*). Può essere attivo un solo account Codex, perché c'è un solo accesso a Codex per computer.

### GitHub Copilot

1. Per una licenza aziendale su un tenant `<nome>.ghe.com`, imposta prima il *Dominio GitHub*.
2. Incolla un Personal Access Token (fine-grained con *Plan* in sola lettura, o classic senza scope) e *Salva token*, oppure accedi con una GitHub OAuth App.

Il token resta nel keyring di sistema (Gestione credenziali di Windows, Portachiavi di macOS, GNOME Keyring o KWallet), non nei file dell'app. Collegare e scollegare passano dal servizio in background: mentre non gira, questi pulsanti sono disattivati.

### GLM (z.ai)

1. Nella console di z.ai, API Keys → crea una chiave di tipo *Personal Coding Plan* (una chiave Standard non legge il piano).
2. Incollala nell'account e *Salva chiave API*. Il servizio la verifica con una lettura e la tiene nel keyring di sistema.

### Mistral

1. Nella console Mistral, API keys → crea una chiave.
2. Incollala nell'account e *Salva chiave API*. Il servizio la verifica con le letture di fatturazione e la tiene nel keyring di sistema.

Un piano Pro ha due quote mensili separate, **API** (le API e gli strumenti di coding) e **Vibe** (il client Mistral Vibe), più un limite settimanale Vibe: il widget le mostra come finestre separate, così vedi quale delle due sta consumando più in fretta. L'API di fatturazione di Mistral è **Beta**: la sua forma può cambiare, l'ambito confermato di questa integrazione è la valutazione personale/interna, e la distribuzione pubblica dell'app con essa resta fuori ambito finché Mistral non chiarisce le condizioni Beta.

**Verifica:** la scheda dell'account nel widget mostra le sue quote. Se manca qualcosa (accesso scaduto, Claude Code non installato, una chiave sbagliata), l'account dice cosa e cosa fare.

Facoltativi, per account: il **calendario di lavoro** (ultima sezione dell'account) e, solo quando il provider non lo comunica, il **giorno di rinnovo**.

Come leggere ogni valore del widget, l'icona nel tray, le impostazioni e le notifiche: [docs/USAGE.it.md](docs/USAGE.it.md).

## Privacy e sicurezza

Cosa gira e chi parla con chi:

- **Sul tuo computer**: il servizio di AIpermiler e l'app. Si parlano solo su `127.0.0.1`, con un token generato a ogni avvio del servizio.
- **Claude**: il servizio avvia il tuo Claude Code, che parla con Anthropic con il tuo accesso. L'app non salva nessuna sessione di claude.ai; quelle salvate dalle versioni precedenti vengono cancellate al primo avvio.
- **Codex**: il servizio avvia il tuo `codex app-server`, che parla con ChatGPT con il tuo accesso. L'app non ne salva nulla; i cookie di chatgpt.com del vecchio login di Codex vengono cancellati al primo avvio.
- **Copilot**: il servizio chiama l'API GitHub del dominio dell'account (github.com o il tuo tenant `.ghe.com`) con il tuo token.
- **GLM**: il servizio chiama l'API dei consumi di z.ai con la tua chiave.
- **Mistral**: il servizio chiama l'API di fatturazione di Mistral (`api.mistral.ai`) con la tua chiave.
- **Aggiornamenti**: l'app legge l'elenco delle GitHub Releases di questo progetto.

Nient'altro viene inviato altrove. Il token Copilot e le chiavi GLM e Mistral restano nel keyring di sistema e non vengono mai mostrati nell'interfaccia né scritti nei log.

- **Cambi di formato**: se un provider cambia il formato della risposta, si apre nel browser una bozza di issue GitHub precompilata con la sola struttura (nomi e tipi dei campi, mai i valori); decidi tu se inviarla. Puoi disattivarla in Impostazioni → Diagnostica.
- **Segnalare un problema**: Impostazioni → Diagnostica → *Crea report di diagnosi (GitHub)* salva un file di testo in Download e apre una bozza di issue. Il file **contiene** i tuoi valori di consumo (percentuali, importi, date di reset) ma nessun nome, id o credenziale. Le issue di questo repository sono **pubbliche**: leggi il file prima di allegarlo, o descrivi il problema senza.
- Codex si legge tramite `codex app-server`, che Codex segna come sperimentale; GLM tramite l'endpoint dei consumi di z.ai, quello che legge il plugin di z.ai stesso, che non è nella sua documentazione delle API; Mistral tramite la sua API di fatturazione, che Mistral segna come Beta. Ognuno di essi può cambiare.

## Sviluppo

Compilare dai sorgenti, test, pacchetti e struttura del progetto: [docs/DEVELOPMENT.it.md](docs/DEVELOPMENT.it.md).

## Licenza

[MIT](LICENSE) © 2026 Daniele 'suppressio'.
