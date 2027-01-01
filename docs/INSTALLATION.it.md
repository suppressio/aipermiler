🌐 [English](INSTALLATION.md) | **Italiano**

# Installare AIpermiler

> Guida utente, attuale: ogni modo di installare per sistema, il solo core, la disinstallazione, l'aggiornamento da versioni vecchie e dove stanno i tuoi dati. La strada breve è nel [README](../README.it.md); il collegamento degli account è nel suo *Primo avvio*.

AIpermiler ha due parti:

- **il core** (`aipermiler-core`): un servizio in background che legge i tuoi account, tiene lo storico e calcola il ritmo. Parte quando accedi, solo per il tuo utente;
- **l'app**: il widget, l'icona nel tray e le Impostazioni. Mostra quello che calcola il core.

Ogni pacchetto qui sotto installa entrambi, salvo dove dice *solo core*. Scarica i file dall'**[ultima release](https://github.com/suppressio/aipermiler/releases/latest)**, sotto *Assets*; le pre-release sono nella pagina [Releases](https://github.com/suppressio/aipermiler/releases).

| Sistema | File |
|---|---|
| Windows | `AIpermiler-Setup-<versione>.exe` |
| macOS, solo Apple Silicon | `AIpermiler-<versione>-arm64.pkg` |
| Debian, Ubuntu | `aipermiler_<versione>_amd64.deb` |
| Linux, qualsiasi distribuzione | `AIpermiler-<versione>.AppImage` |
| Debian, Ubuntu, solo core | `aipermiler-core-<versione>-linux-amd64.deb` |
| Linux, solo core, altre distribuzioni | `aipermiler-core-<versione>-linux-x64.tar.gz` |

I pacchetti non sono firmati: Windows SmartScreen e macOS Gatekeeper avvisano la prima volta.

## Windows

### Installare

1. Avvia `AIpermiler-Setup-<versione>.exe`. Se SmartScreen lo blocca, scegli *Ulteriori informazioni* → *Esegui comunque*.
2. Scegli i componenti:
   - **Core di AIpermiler**: sempre installato;
   - **App**: togli la spunta per il solo core;
   - **Riga di comando**: mette `aipermiler-core` nel `PATH`.
3. Completa l'installer. Non servono diritti di amministratore: tutto va sotto il tuo utente (`%LOCALAPPDATA%\Programs`).

**Verifica:** AIpermiler si apre; in Impostazioni → Servizio il servizio è in esecuzione.

**Aggiornare:** avvia il nuovo installer. Parte dai componenti scelti l'ultima volta; un componente installato a cui togli la spunta viene rimosso.

**Da 0.6.x:** avvia il nuovo installer sopra la versione installata. La vecchia app e il suo servizio vengono sostituiti.

**Installazione da script:** `AIpermiler-Setup-<versione>.exe /S`, con `--no-app` per il solo core o `--no-path` senza la riga di comando. Senza queste opzioni un aggiornamento mantiene i componenti già scelti.

### Disinstallare

1. Impostazioni → App → AIpermiler → *Disinstalla*.
2. Togli la spunta al core per rimuovere solo l'app e lasciare il servizio attivo. Rimuovere il core rimuove anche l'app.

Da script: il programma di disinstallazione accetta `/S`, e `/S --keep-core` per rimuovere solo l'app. In entrambi i casi i tuoi dati restano (vedi [Dove stanno i tuoi dati](#dove-stanno-i-tuoi-dati)).

## macOS (Apple Silicon)

Non c'è un pacchetto per i Mac Intel. Provato su un Mac Apple Silicon con macOS 26.

### Installare

1. Apri `AIpermiler-<versione>-arm64.pkg`.
2. Se macOS lo blocca (il pacchetto non è firmato): Impostazioni di Sistema → Privacy e sicurezza → *Apri comunque*. Su macOS 26 l'avviso può offrire solo *Sposta nel Cestino* e *Fine*: scegli *Fine* e installa invece dal Terminale, al passo 4.
3. Nell'installer togli la spunta all'app per il solo core. Chiede la password di amministratore, perché scrive in `/usr/local/bin` e in Applicazioni.
4. Solo se al passo 2 non c'era *Apri comunque*, nel Terminale:

   ```bash
   sudo installer -pkg ~/Downloads/AIpermiler-<versione>-arm64.pkg -target /
   ```

   Chiede la password e termina con `The install was successful.` Gatekeeper controlla quello che apri dal Finder, non `installer`.

Il core va in `/usr/local/bin/aipermiler-core` e parte quando accedi; l'app va in Applicazioni e si apre senza altri avvisi.

**Verifica:** nel Terminale, `aipermiler-core service status` stampa una riga con `installed` e `running`.

**Da 0.6.x:** avvia l'installer. L'app viene sostituita, e il suo servizio con lei.

### Disinstallare

1. Sposta AIpermiler da Applicazioni al Cestino: il core e i tuoi dati restano.
2. Per rimuovere anche il core, nel Terminale:

   ```bash
   aipermiler-core service uninstall
   sudo rm /usr/local/bin/aipermiler-core
   ```

## Linux

### Debian e Ubuntu

1. Dalla cartella in cui l'hai scaricato:

   ```bash
   sudo apt install ./aipermiler_*.deb
   ```

2. Installato con `sudo` (o una richiesta `pkexec`), avvia il servizio per l'utente che installa, e a ogni suo accesso. Un software center può installarlo senza dire chi sei: in quel caso attiva il servizio da Impostazioni → Servizio.
3. Un altro utente dello stesso computer attiva il servizio con `aipermiler-core service install`, oppure da Impostazioni → Servizio.

**Verifica:** `aipermiler-core service status` stampa una riga con `installed` e `running`. Il comando `aipermiler` apre l'app.

**Gli aggiornamenti** riavviano il servizio. **Da 0.6.7 o 0.6.8:** il nuovo file sostituisce i vecchi pacchetti (due nella 0.6.8, l'app e il core) e registra il servizio per te; un altro utente dello stesso computer che lo aveva lo riattiva da Impostazioni → Servizio.

**Disinstallare:** `sudo apt remove aipermiler` ferma il servizio; i tuoi dati restano.

### AppImage (qualsiasi distribuzione)

1. Rendila eseguibile e avviala:

   ```bash
   chmod +x AIpermiler-*.AppImage
   ./AIpermiler-*.AppImage
   ```

2. L'AppImage ha un suo core e fa girare il servizio solo mentre l'app è aperta: Impostazioni → Servizio → *Avvia*. Non può installare il servizio all'accesso, perché gira da una cartella temporanea: per quello usa il `.deb` o l'archivio del core.

### Icona nella tray su GNOME

GNOME mostra le icone della tray solo con l'estensione AppIndicator. Senza, AIpermiler non ha icona, quindi manca il menu della tray per riaprire il widget o per uscire. Su Debian:

1. Installa l'estensione, poi esci e rientra nella sessione:

   ```bash
   sudo apt install gnome-shell-extension-appindicator
   ```

2. Attivala:

   ```bash
   gnome-extensions enable ubuntu-appindicators@ubuntu.com
   ```

**Verifica:** l'icona di AIpermiler è nella barra in alto mentre l'app è aperta.

### Solo core (un server, senza app)

- **Debian, Ubuntu:** `sudo apt install ./aipermiler-core-*.deb`. Installare il `.deb` completo sopra lo sostituisce; per tornare al solo core, rimuovi prima `aipermiler`.
- **Altre distribuzioni:** scompatta `aipermiler-core-<versione>-linux-x64.tar.gz` e segui il suo `INSTALL.txt`.

**Verifica:** `aipermiler-core service status`, come sopra.

## Aggiornamenti

L'app controlla le nuove versioni all'avvio e ogni 24 ore. Quando ne esce una mostra una notifica che apre il download giusto nel browser; installala come sopra, sopra la versione vecchia.

## Aggiornare da versioni vecchie

- **Dalla v0.6.x alla v0.7.0 o successive:** il core tiene impostazioni e storico in un suo store. Avvia una volta lo [script di migrazione](UPGRADE-TO-0.7.it.md) e tornano; il vecchio file dell'app non viene mai modificato.
- **Da IA Hypermiler (v0.4.x):** dalla v0.5.0 l'app si chiama AIpermiler. Le versioni fino alla 0.4.18 annunciano l'aggiornamento ma non riescono ad aprirne il download: scarica la v0.5.0 dalla pagina [Releases](https://github.com/suppressio/aipermiler/releases), avviala una volta (sposta impostazioni, account e storico), poi aggiorna. Sei già sulla v0.6.0 o successive e i tuoi account sono spariti? Avvia lo [script di migrazione per la v0.4.x](UPGRADE-FROM-0.4.it.md).

## Dove stanno i tuoi dati

| Sistema | Core (impostazioni, account, storico) | App (impostazioni di finestra e visualizzazione) |
|---|---|---|
| Windows | `%APPDATA%\aipermiler\store.json` | `%APPDATA%\AIpermiler\` |
| macOS | `~/Library/Application Support/aipermiler/store.json` | `~/Library/Application Support/AIpermiler/` |
| Linux | `~/.config/aipermiler/store.json` | `~/.config/AIpermiler/` |

Accanto a `store.json`, la cartella `pacing-log` tiene ogni lettura dei consumi degli ultimi 90 giorni (la conservazione dello storico), per tarare gli avvisi sul ritmo. Resta su questo computer e si può cancellare.

Su Linux, `~/.config` è `$XDG_CONFIG_HOME` quando è impostata. Il token Copilot e la chiave GLM non sono in questi file: stanno nel keyring di sistema.
