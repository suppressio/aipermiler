🌐 [English](README.md) | **Italiano**

# AIpermiler

**Vai più lontano con meno token.** L'hypermiling, per la tua quota AI.

Un piccolo widget sempre in primo piano, per Windows, macOS e Linux, che ti dice a che ritmo stai usando le quote di **Claude**, **GitHub Copilot**, **Codex** (abbonamento ChatGPT) e **GLM** (GLM Coding Plan di z.ai) e quanto puoi ancora usare oggi perché la quota arrivi al rinnovo.

> **Le quote di Claude richiedono Claude Code.** Anthropic non consente alle app di terzi di accedere a claude.ai né di salvarne la sessione ([Claude Code legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)). Dalla v0.6.0 l'app legge le quote di Claude tramite [Claude Code](https://code.claude.com/docs/en/setup) installato e con accesso su questo computer, con il tuo accesso.

<p align="center"><img src="docs/screenshots/widget-it.png" alt="Il widget di AIpermiler con dati di esempio" width="406"></p>

<sub>Dati di esempio, non un account reale.</sub>

- **Più account**, Copilot, Codex e GLM in qualsiasi combinazione (per esempio un account Codex personale e una licenza Copilot aziendale); un account Claude porta gli insight locali.
- **I tuoi giorni lavorativi**: ogni account può seguire un suo orario (giornata intera, mezza o libera per ogni giorno della settimana), così i weekend non contano come tempo in cui avresti potuto usare la quota.
- **Un budget per oggi**, ricalcolato ogni mattina da quanto resta.
- **Notifiche** quando al ritmo attuale un limite si esaurisce prima del suo reset, quando il consumo di oggi va molto oltre il budget di oggi, e quando una buona parte di un limite settimanale o mensile resterebbe inutilizzata.
- Interfaccia in italiano e inglese.

> Progetto personale in sviluppo attivo (`v0.x-beta`). Cosa è previsto e cosa è in corso: [roadmap](https://github.com/users/suppressio/projects/5).

---

## Installazione

Apri l'**[ultima release](https://github.com/suppressio/aipermiler/releases/latest)** e scarica, sotto *Assets*, il file per il tuo sistema:

| Sistema | File |
|---|---|
| Windows | `AIpermiler-Setup-<versione>.exe` |
| macOS (Apple Silicon) | `AIpermiler-<versione>-arm64.pkg` |
| Linux, qualsiasi distribuzione | `AIpermiler-<versione>.AppImage` |
| Debian, Ubuntu | `aipermiler_<versione>_amd64.deb` (app e core) |
| Debian, Ubuntu, solo il core (senza app) | `aipermiler-core-<versione>-linux-amd64.deb` |
| Linux, solo il core (altre distribuzioni) | `aipermiler-core-<versione>-linux-x64.tar.gz` |

Le altre versioni, comprese le pre-release di test, sono nella pagina [Releases](https://github.com/suppressio/aipermiler/releases).

**Windows.** L'installer ha tre componenti: il core di AIpermiler (sempre installato: legge i tuoi account in background e parte quando accedi, solo per il tuo utente, senza diritti di amministratore), l'app e la riga di comando (`aipermiler-core` nel tuo `PATH`). Togli la spunta all'app per avere solo il core. La disinstallazione da Impostazioni → App offre la stessa scelta: togli la spunta al core per rimuovere solo l'app e lasciare acceso il servizio (rimuovere il core rimuove anche l'app); i tuoi dati restano in entrambi i casi. Venendo dalla 0.6.x, esegui il nuovo installer sopra: la vecchia app e il suo servizio vengono sostituiti. Per installazioni automatiche: `/S`, con `--no-app` o `--no-path`; il programma di disinstallazione accetta `/S --keep-core`.

**macOS.** L'installer ha due componenti, come su Windows: il core di AIpermiler (sempre installato, come `aipermiler-core` in `/usr/local/bin`; parte quando accedi, solo per il tuo utente) e l'app, in Applicazioni. Chiede la password di amministratore, come ogni installer che scrive lì. Togli la spunta all'app per avere solo il core. Spostare l'app nel Cestino lascia il core e i tuoi dati; per togliere anche il core: `aipermiler-core service uninstall`, poi `sudo rm /usr/local/bin/aipermiler-core`. Venendo dalla 0.6.x, esegui l'installer: l'app viene sostituita e il suo servizio con lei. L'installer non è firmato: le versioni recenti di macOS lo bloccano quando lo apri. Impostazioni di Sistema → Privacy e sicurezza può allora offrire *Apri comunque*; su macOS 26 l'avviso può mostrare solo *Sposta nel Cestino* e *Fine*. In quel caso scegli *Fine* e installalo dal Terminale (Gatekeeper controlla ciò che apri dal Finder, non `installer`):

```
sudo installer -pkg ~/Downloads/AIpermiler-<versione>-arm64.pkg -target /
```

Chiede la password e finisce con `The install was successful.` L'app che installa si apre senza nessuno dei due passaggi. Provato su un Mac Apple Silicon con macOS 26.

**Linux.** Su Debian e Ubuntu un solo file contiene tutto: `aipermiler_<versione>_amd64.deb`. Installalo dalla cartella in cui l'hai scaricato:

```bash
sudo apt install ./aipermiler_*.deb
```

Installa l'app e il comando `aipermiler-core` e, installato con `sudo` (o una richiesta di `pkexec`), avvia il servizio di AIpermiler per l'utente che lo installa; da lì parte a ogni suo accesso. Un centro software può installarlo senza dire chi sei: in quel caso accendi il servizio da Impostazioni → Servizio. Un altro utente dello stesso computer lo accende con `aipermiler-core service install`, oppure da Impostazioni → Servizio. Un aggiornamento riavvia il servizio. Venendo dalla 0.6.7 o dalla 0.6.8, il file nuovo sostituisce i vecchi pacchetti (nella 0.6.8 app e core erano due) e registra il servizio per te; un altro utente dello stesso computer che lo aveva lo riaccende da Impostazioni → Servizio. Rimuoverlo (`sudo apt remove aipermiler`) ferma il servizio; i tuoi dati restano. Il comando `aipermiler` apre l'app; `aipermiler-core` è il core.

Il file `aipermiler-core-…-linux-amd64.deb` serve solo su un computer senza l'app, per esempio un server: contiene il core e il suo servizio, niente app. Installarci sopra il file completo lo sostituisce; per tornare al solo core, rimuovi prima `aipermiler`. L'AppImage ha il suo core e fa girare il servizio solo finché è aperta; il tarball contiene solo il core, con i passi nel suo `INSTALL.txt`.

I pacchetti non sono firmati: Windows SmartScreen e macOS Gatekeeper mostrano un avviso la prima volta. L'app controlla le nuove versioni all'avvio e ogni 24 ore e apre nel browser il download giusto.

**Arrivi da IA Hypermiler (v0.4.x)?** Dalla v0.5.0 l'app si chiama AIpermiler. Le versioni fino alla 0.4.18 annunciano l'aggiornamento ma non riescono ad aprirne il download: scaricalo a mano dall'[ultima release](https://github.com/suppressio/aipermiler/releases/latest). Installalo come al solito: su Windows e su Debian/Ubuntu sostituisce IA Hypermiler, mentre su macOS e con l'AppImage puoi cancellare la vecchia app dopo. Al primo avvio impostazioni, account e storico vengono spostati, e gli account Copilot collegati restano collegati. Dalla v0.6.0 l'aggiornamento diretto dalla v0.4.x non è più supportato: installa prima la v0.5.0, avviala una volta, poi aggiorna. Sei già sulla v0.6.0 o successiva e gli account sono spariti? Lancia lo [script di migrazione](docs/UPGRADE-FROM-0.4.it.md).

**Aggiornamento alla v0.7.0** (non ancora rilasciata): il core in Go tiene impostazioni e storico nel proprio store. Lancia lo [script di migrazione](docs/UPGRADE-TO-0.7.it.md) una volta e tornano; il vecchio file dell'app non viene mai modificato.

## Primo avvio

1. Apri **Impostazioni** (⚙ nel widget, o dall'icona nel tray) → **Aggiungi account**.
2. **Claude**: serve [Claude Code](https://code.claude.com/docs/en/setup) installato e con accesso su questo computer con il tuo abbonamento Claude (esegui `claude` una volta e accedi). Aggiungi un account con questo provider: legge i limiti di 5 ore e 7 giorni tramite il tuo accesso a Claude Code, senza finestre di login e senza sessioni claude.ai salvate dall'app. Ogni lettura apre una breve sessione di Claude Code che chiede solo `/usage` (nessuna richiesta al modello, quindi non consuma la tua quota), a ogni aggiornamento (ogni 30 minuti come impostazione predefinita). Se Claude Code è installato in un posto insolito, indica il percorso nell'account (*Programma Claude Code*). Senza accesso, senza Claude Code installato, con un accesso tramite API key, o quando Claude Code aspetta una risposta sua (primo avvio, una API key nell'ambiente), l'account lo dice e indica cosa fare. Un solo account Claude può essere attivo, perché c'è un solo accesso a Claude Code per computer.
   **Codex (ChatGPT)**: serve Codex con accesso su questo computer, la [Codex CLI](https://developers.openai.com/codex/cli) (`codex login`) o l'estensione Codex di VS Code. Aggiungi un account con questo provider: legge subito l'utilizzo, tramite il tuo accesso a Codex, senza finestre di login e senza sessioni ChatGPT salvate dall'app. Se Codex è installato in un posto insolito, indica il percorso nell'account (*Programma Codex*). Senza accesso, l'account lo dice e ti indica dove accedere. Un solo account Codex può essere attivo, perché c'è un solo accesso a Codex per computer (#188 segue un accesso per account).
   **GitHub Copilot**: incolla un Personal Access Token (fine-grained con *Plan* in sola lettura, o classic senza scope), oppure accedi con una GitHub OAuth App. Per una licenza aziendale su un tenant `<nome>.ghe.com`, imposta prima il dominio GitHub. Il token si conserva nel portachiavi di sistema (Gestione credenziali di Windows, Portachiavi di macOS, GNOME Keyring o KWallet su Linux), non nei file dell'app; un token salvato da una versione precedente viene spostato lì al primo avvio. Il collegamento e lo scollegamento di un account Copilot passano dal servizio di AIpermiler: finché non è avviato quei pulsanti sono disattivati e le Impostazioni lo dicono.
   **GLM (z.ai)**: crea una chiave API di tipo *Personal Coding Plan* nella console di z.ai (API Keys → Personal Coding Plan; una chiave Standard non legge il piano) e incollala nell'account. La chiave si conserva nel portachiavi di sistema, come il token di Copilot, mai nei file dell'app; l'app legge con quella i crediti di 5 ore e settimanali del piano. Il collegamento e lo scollegamento passano dal servizio di AIpermiler, come per Copilot.
3. Facoltativo, per ogni account: il **calendario di lavoro** (ultima sezione dell'account) e, solo se il provider non lo comunica, il **giorno di rinnovo**.

Il badge nel tray mostra un account e una finestra di limite come numero colorato (sulla stessa scala del ritmo del widget: verde quando sei in linea o senza un periodo noto, arancione e poi rosso quando sei avanti, blu e poi viola quando sei indietro; grigio se non aggiornato; su macOS, testo accanto all'icona). Scegli **Disattivato**, **Auto** o un **account · finestra** dal menu del tray o da Impostazioni → Aspetto. Auto segue la finestra critica dell'ultimo account il cui utilizzo è aumentato, resta fermo durante l'inattività e parte dall'utilizzo più alto. Il pannello resta sulla vista che stai leggendo. Un clic su un account o una finestra del pannello cambia solo il pannello, in ogni modalità; in Manuale, scegliere una vista dal tray o dalle Impostazioni porta il pannello su quella vista. Se l'account manuale è disabilitato o la finestra scompare, la voce selezionata è disabilitata e compare temporaneamente il valore Auto; la preferenza ritorna quando disponibile. Con **Avvisi critici** attivo (predefinito), ogni altra vista che al ritmo attuale si esaurisce prima del suo reset (la stessa della notifica di eccesso) compare a turno con il suo uso, dalla più alta, tra un badge normale e l'altro ogni 2 secondi in rosso (`!95`, oppure `100`; macOS `!95%`), indipendentemente dalle animazioni della finestra. Disattivare il badge disattiva anche gli avvisi. Il tooltip elenca tutti gli account. Chiudendo il widget l'app resta nel tray; *Esci* è nel suo menu.

---

## Come leggere il widget

Tutti i valori qui sotto riguardano la finestra di quota mostrata, di solito quella che richiede più attenzione. Con più account c'è una scheda per account; con più finestre di quota (per esempio il limite di 5 ore e quello settimanale di Claude) una lista sopra il valore principale le mostra tutte con un breve verdetto. Clicca una riga per vedere quella finestra.

Codex mostra il **Limite 5 ore** e il **Limite settimanale**, entrambi rolling. Come per le altre finestre rolling, il limite di 5 ore si legge in ore: tempo al reset, previsionale al reset e autonomia al ritmo attuale, con gli indicatori giornalieri nascosti. Il limite settimanale si legge per giorno lavorativo.

GLM (z.ai) mostra i **Crediti 5 ore** e i **Crediti settimanali** del Coding Plan, due finestre di durata fissa (nessun mese di calendario), lette come quelle di Codex: la finestra di 5 ore in ore, la settimanale per giorno lavorativo, con i crediti usati sul totale del piano sotto la percentuale. I crediti di 5 ore si azzerano 5 ore dopo il primo uso nella finestra; quelli settimanali ogni 7 giorni dall'abbonamento, qualunque sia l'uso.

### Vista compatta

Il triangolo nella barra del titolo (tra riduci a icona e chiudi) riduce il widget alla sola percentuale e alla barra del consumo istantaneo della finestra con cui si apre; la finestra ha poi dimensione fissa. Un nuovo clic riporta alla vista completa, con la dimensione e la posizione precedenti. La scelta è ricordata tra i riavvii.

### Il verdetto di ogni finestra

Si basa sulla quota che resta **adesso**, ripartita sui giorni lavorativi fino al reset, confrontata con una ripartizione uniforme di tutto il periodo:

| Verdetto | Significato |
|---|---|
| **in linea** | entro ±5% della ripartizione uniforme |
| **margine** | hai usato meno del previsto: hai più quota al giorno a disposizione |
| **quota ridotta** | hai usato più del previsto: resta meno quota al giorno |
| **a rischio** | resta meno di metà della ripartizione uniforme al giorno, oppure al ritmo attuale finiresti prima del reset |

### Valore principale

La percentuale di quota usata e, sotto, il valore assoluto quando il provider lo fornisce (per esempio i crediti AI di Copilot, i crediti GLM, il credito extra di Claude in USD) e la data di rinnovo.

Quando l'ultima lettura di un account non è riuscita, il suo valore è in grigio, la sua tab mostra ⚠ e la riga sotto dice "dato non aggiornato", con l'ora dell'ultimo aggiornamento riuscito e il motivo. L'app tiene gli ultimi valori e riprova al prossimo aggiornamento. Subito dopo un riavvio del servizio di AIpermiler la riga dice invece "aggiornamento in corso": nulla è andato storto, il servizio non ha ancora riletto l'account. Quando il servizio di AIpermiler non è attivo, il widget mostra solo i valori delle quote, letti direttamente, e la riga dice che il servizio non è attivo: ritmo, budget, grafico e consigli vengono dal servizio.

### Consumo istantaneo

A che velocità stai usando la quota in questo momento, in % della quota all'ora.

- **Come si calcola**: quanto è salito il consumo nell'ultima ora circa di letture; dopo il reset di una finestra, dalla prima lettura successiva al reset. Mentre il consumo sale il servizio di AIpermiler interroga il provider ogni 5 minuti, altrimenti all'intervallo scelto nelle Impostazioni (30 minuti di default).
- **Target** (la tacca bianca): la quota oraria uniforme sulle ore lavorative del periodo; quando sei indietro, il ritmo più basso che ti porta esattamente al 100% al reset. Non sale mai perché il reset è vicino.
- **Limite** (mostrato dopo il target quando è più alto, per esempio `0,57%/h · target 0,57%/h · limite 331%/h`): il ritmo più veloce che non esaurisce la quota prima del reset. È un tetto, non un ritmo da seguire: vicino al reset diventa molto grande mentre il target resta uguale.
- **Come leggerlo**: la tacca è sempre a metà. Le tacche leggere segnano metà del target (a sinistra) e il doppio (a destra), e l'estremità destra vale quattro volte il target o più. La barra diventa rossa sopra il target. Un picco breve va bene; una barra rossa per ore è il segnale da tenere d'occhio.
- **Frecce sullo sfondo**: mostrano dove sta andando il tuo ritmo. `>>>` indica che sta accelerando, `<<<` che sta rallentando: il ritmo dell'ultima ora confrontato con la stessa misura di 30 minuti prima, oltre il rumore delle letture. Occupano tutta la barra e spariscono quando il ritmo è stabile, in attesa di abbastanza letture o quando l'ultima lettura non è riuscita. Compaiono solo con le animazioni della finestra attive e la riduzione del movimento del sistema spenta.

### Consumo giornaliero vs budget

Uno spazio per giorno: gli ultimi 7 o 30 giorni (Impostazioni → Intervallo grafico), poi i prossimi 2 o 5. Oggi è lo spazio con lo sfondo chiaro.

- **Barra larga**: quanto hai usato quel giorno. Rossa se ha superato il budget di quel giorno.
- **Barretta sottile accanto**: la ripartizione uniforme di una giornata lavorativa intera. La parte colorata è la quota lavorativa di quel giorno (tutta, o metà in una mezza giornata); la parte grigia è la quota che quel giorno non ha (tutta in un giorno libero).
- **Linea tratteggiata**, la parte che si muove:
  - su un giorno passato, il budget che avevi **quella mattina**;
  - oggi, il **budget di oggi**;
  - sui giorni a venire, quanto resta **ridistribuito** sui giorni lavorativi fino al reset.

  Una giornata pesante abbassa la linea dei giorni successivi; una leggera la alza.
- **Quota ideale** (in alto a destra): la ripartizione uniforme di una giornata lavorativa intera su tutto il periodo.

### Oggi: usato / budget

Quanto hai usato oggi rispetto al **budget di oggi**: quello che restava stamattina, diviso per i giorni lavorativi fino al reset (oggi compreso), per la quota di oggi (metà in una mezza giornata). Resta fisso per tutta la giornata.

Sotto: la quota che resta per giorno lavorativo da ora in poi, accanto a quella ideale, e quanto ti resta oggi o di quanto sei oltre.

### Ritmo e costanza

- **Ritmo**: il tuo ritmo medio dall'inizio del periodo, sui giorni lavorativi, rispetto al ritmo costante che usa tutta la quota entro il reset. 100% è in linea, 120% è il 20% più veloce, 80% più lento. Colorato come il valore principale, attorno al 100%.
- **Costanza** (stelle, sull'intervallo del grafico): quanto ogni giorno lavorativo è rimasto vicino alla sua quota, nelle due direzioni. Per ogni giorno la distanza dalla quota conta fino al 100% (un giorno senza uso è lontano quanto un giorno al doppio della quota), poi la media: 5 stelle fino al 10%, 4 fino al 25%, 3 fino al 50%, 2 fino al 75%, 1 oltre. Passando il mouse sulle stelle leggi la distanza media.

### Previsionale

Dove arriveresti al reset continuando così: metà ritmo medio del periodo, metà ritmo degli ultimi tre giorni lavorativi completi. Può superare il 100%: serve proprio a vederlo.

### Giorni a scadenza

I giorni di calendario fino al reset e, tra parentesi, i giorni lavorativi secondo l'orario dell'account.

### Autonomia stimata

Per quanti giorni lavorativi basta la quota al ritmo attuale. **Compare solo se finiresti prima del reset**: altrimenti ripeterebbe soltanto il previsionale.

### Picco / media giornaliera

Il tuo giorno più pesante e la media tra i giorni completi dell'intervallo del grafico. Compare da due giorni completi in poi.

### Streak sotto budget

Giorni completi consecutivi, fino a ieri, rimasti entro il loro budget: gli stessi giorni che nel grafico non sono rossi. I giorni liberi senza consumo vengono saltati. Nascosto finché è 0.

### Consigli

Compaiono solo quando aggiungono qualcosa che i numeri sopra non dicono: finiresti prima del reset (e di quanto rallentare), a questo ritmo parte della quota resterebbe inutilizzata (previsionale sotto il 95%), una quota quasi esaurita vicino al reset, oppure (con gli insight locali) un legame tra i tuoi giorni più pesanti e i contesti molto lunghi.

### Colori

- **Valore principale e barre delle finestre** dicono se sei in linea con il ritmo, non quanto hai usato: restano neutri quando sei dove dovresti essere oggi, diventano **arancioni** e poi **rossi** quando sei avanti (stai usando la quota troppo in fretta), **blu** e poi **viola** quando sei indietro (parte della quota resterebbe inutilizzata). Il colore è pieno a 5 punti da dove dovresti essere. Una tacca sottile su ogni barra segna quel punto, e passando il mouse sulla barra o sul valore principale lo leggi ("Ideale oggi: 46%"): la parte del tempo di lavoro del periodo già trascorsa. Una finestra senza periodo noto (senza inizio o senza reset) non è colorata.
- **Previsionale** e **Ritmo** seguono la stessa scala attorno al 100%: neutro quando useresti esattamente tutta la quota entro il reset, rosso sopra, viola sotto. Nessun colore finché è una stima preliminare.
- La barra di una finestra a rischio o esaurita resta rossa qualunque sia il ritmo.
- **Oggi: usato / budget** diventa **arancione** quando hai usato l'80% del budget di oggi e **rosso** solo quando lo superi.
- **Le barre del grafico** sono rosse quando quel giorno ha superato il suo budget (la linea tratteggiata).

### Insight locali (Claude Code, facoltativi)

Se li attivi su un account Claude, l'app legge le sessioni di Claude Code su questo computer (solo conteggi di token e nomi degli strumenti, mai il contenuto dei messaggi). Mostra quanta parte del tuo uso viene da contesti molto lunghi (oltre 150k) o da sessioni molto lunghe, e gli strumenti più usati. Mostra anche i token di output prodotti per ogni 1% di quota Claude usata. I token contano nel giorno di ogni risposta, subagent compresi. Le brevi sessioni che l'app apre per leggere le quote non vengono contate.

---

## Impostazioni

| Sezione | Cosa puoi impostare |
|---|---|
| **Account** | aggiungere, connettere, disconnettere (cancella la sessione salvata), attivare/disattivare; per account: nome, calendario di lavoro, giorno di rinnovo se il provider non lo comunica, insight locali di Claude, dominio e autenticazione Copilot |
| **Aspetto** | lingua, stile della finestra (chiaro, scuro, trasparente), intervallo del grafico (7 o 30 giorni), intervallo di aggiornamento, colore d'accento, animazioni della finestra (attive di default) |
| **Notifiche** | notifiche sul ritmo: **Off**, **Solo eccesso** o **Tutte** (predefinito) |
| **Servizio** | il servizio di AIpermiler, che legge i tuoi account in background: installarlo (poi parte quando accedi, solo per il tuo utente, senza diritti di amministratore), avviarlo, fermarlo, disinstallarlo, avvio all'accesso sì o no. Finché non è avviato, un avviso in alto offre Installa o Avvia, e gli account diventano modificabili appena parte. L'AppImage non può installarlo (gira da una cartella temporanea): il suo Avvia fa girare il servizio solo finché l'app è aperta; per averlo all'accesso installa il pacchetto `.deb` o l'archivio del core |
| **Aggiornamenti** | versione installata, controllo manuale e automatico; **Guida** apre questa pagina |
| **Diagnostica** | segnalazione automatica di un cambio di formato del provider; file di report di diagnosi |

Le animazioni della finestra fanno risplendere e lampeggiare ogni 10 secondi i valori rossi quando l'account visualizzato ha una quota a rischio o esaurita (in vista compatta, il nome dell'account sotto il valore), cifre scorrevoli quando cambia la percentuale principale e un segmento nel colore d'accento attorno alla finestra durante ogni aggiornamento, avviato dal widget, dal timer, dal tray o dalle Impostazioni. Le sezioni del consiglio e degli insight locali si aprono e chiudono con una breve sfumatura e uno scorrimento; lo stesso effetto accompagna il passaggio fra vista compatta e completa, con la freccia rivolta in alto nella compatta e in basso nella completa. Disattivandole i cambi di vista sono immediati, i valori rossi restano illuminati senza lampeggio e le frecce di consumo spariscono, e ruota solo l'icona di aggiornamento. Con la preferenza di sistema per ridurre il movimento non si muove nulla: l'aggiornamento usa un'icona attenuata con tooltip «Aggiornamento…». Gli effetti si fermano a finestra nascosta o ridotta a icona; il tray alterna i valori solo in presenza di un avviso critico.

## Notifiche

Seguono il ritmo, non una percentuale fissa. Scegli quante in Impostazioni → Notifiche: **Off**, **Solo eccesso** (le prime tre qui sotto) o **Tutte** (predefinito).

- **Si esaurisce prima del reset**: quando il previsionale arriva al 115%, "al ritmo attuale Claude · 7 giorni si esaurisce gio 6 nov, prima del reset di sab 8 nov"; sulla finestra a 5 ore con l'ora ("si esaurisce alle 12:40, prima del reset delle 14:00"). Di nuovo a 125%, 135%… su un limite settimanale o mensile al massimo una volta al giorno, sulla finestra a 5 ore a ogni scalino; quando il previsionale scende sotto il 115% si riparte da capo. Non finché il previsionale è preliminare.
- **Quasi esaurita**: una volta per limite e periodo, quando arriva al 98%, finestra a 5 ore compresa: "la quota è quasi finita. Fermati a un buon punto e, se serve, fatti preparare un prompt per continuare la sessione in un altro modo."
- **Ritmo di oggi**: quando il consumo di oggi supera 1,5 volte il budget di oggi, una volta al giorno per account. Ti avvisa il giorno in cui le cose si mettono male, quando c'è ancora tempo per correggere.
- **Quota inutilizzata** (solo Tutte): una volta per periodo, quando sono passati tre quarti dei giorni lavorativi di un limite settimanale o mensile e il previsionale è sotto l'80%: "ancora 50% disponibile; a questo ritmo circa il 21% resterà inutilizzato al reset". Mai sulla finestra a 5 ore, che avviserebbe ogni poche ore, anche di notte.

## Privacy e sicurezza

- Il token di Copilot e la chiave API di GLM sono salvati solo sul tuo computer, nel portachiavi di sistema, e non vengono mai mostrati all'interfaccia né scritti nei log. Le sessioni di claude.ai salvate dalle versioni precedenti vengono cancellate al primo avvio, e così i cookie chatgpt.com del vecchio login Codex: Codex ora si legge tramite il tuo accesso a Codex, di cui l'app non salva nulla.
- L'app parla solo con l'API GitHub del tuo dominio, con Codex su questo computer (che parla da sé con ChatGPT), con l'API di utilizzo di z.ai per GLM e con GitHub Releases per il controllo aggiornamenti. Nient'altro viene inviato altrove.
- **Segnalare un problema**: Impostazioni → Diagnostica → *Crea report di diagnosi* salva un file di testo in Download e apre una bozza di issue su GitHub. Il file **contiene** i tuoi valori di consumo (percentuali, importi, date di reset) ma nessun nome, id o credenziale. Le issue di questo repository sono **pubbliche**: leggi il file prima di allegarlo, oppure descrivi il problema senza.
- Codex si legge tramite `codex app-server`, un comando che Codex segna come sperimentale, quindi può cambiare. GLM si legge tramite l'endpoint di utilizzo di z.ai, quello che legge il plugin ufficiale di z.ai, che non è nella sua reference delle API: può cambiare anche lui. Se un provider cambia il formato delle risposte, si apre una bozza di issue precompilata con la sola struttura (nomi e tipi dei campi, mai i valori). Puoi disattivarla nelle Impostazioni.

---

## Sviluppo

Compilazione dai sorgenti, test, packaging e struttura del progetto sono in [docs/DEVELOPMENT.it.md](docs/DEVELOPMENT.it.md).

## Licenza

[MIT](LICENSE) © 2026 Daniele 'suppressio'.
