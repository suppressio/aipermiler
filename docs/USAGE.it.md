🌐 [English](USAGE.md) | **Italiano**

# Usare AIpermiler

> Guida utente, attuale: come leggere ogni valore del widget e del tray, cosa fa ogni impostazione e quando arrivano le notifiche. L'installazione è in [INSTALLATION.it.md](INSTALLATION.it.md), il primo avvio nel [README](../README.it.md); le definizioni esatte di ogni numero sono in [PACING.it.md](PACING.it.md).

<p align="center"><img src="screenshots/usage-widget-it.png" alt="Il widget di AIpermiler con dati di esempio, con un'etichetta accanto a ogni elemento: i pulsanti della barra del titolo, le schede degli account, le finestre di quota, il valore principale, il consumo istantaneo, il grafico giornaliero, il budget di oggi, le metriche di ritmo, il consiglio e gli insight locali" width="936"></p>

[Aggiorna](#come-leggere-il-widget) · [Vista compatta](#vista-compatta) · [Account](#come-leggere-il-widget) · [Il verdetto di ogni finestra](#il-verdetto-di-ogni-finestra) · [Valore principale](#valore-principale) · [Consumo istantaneo](#consumo-istantaneo) · [Consumo giornaliero vs budget](#consumo-giornaliero-vs-budget) · [Oggi: usato / budget](#oggi-usato--budget) · [Ritmo](#ritmo-e-costanza) · [Costanza](#ritmo-e-costanza) · [Previsionale](#previsionale) · [Giorni a scadenza](#giorni-a-scadenza) · [Autonomia stimata](#autonomia-stimata) · [Picco / media giornaliera](#picco--media-giornaliera) · [Streak sotto budget](#streak-sotto-budget) · [Consigli](#consigli) · [Insight locali (Claude Code)](#insight-locali-claude-code)

## Come leggere il widget

Tutti i valori qui sotto riguardano la finestra di quota mostrata, di solito quella che richiede più attenzione. Con più account c'è una scheda per account; con più finestre di quota (per esempio il limite di 5 ore e quello settimanale di Claude) una lista sopra il valore principale le mostra tutte con un breve verdetto. Clicca una riga per vedere quella finestra. Quando il provider annuncia un moltiplicatore di quota, la finestra mostra un contrassegno accanto al nome: vedi [Offerte sulla quota](#offerte-sulla-quota).

Codex mostra il **Limite 5 ore** e il **Limite settimanale**, entrambi rolling, e un **Limite 30 giorni** quando Codex lo riporta. Come per le altre finestre rolling, il limite di 5 ore si legge in ore: tempo al reset, previsionale al reset e autonomia al ritmo attuale, con gli indicatori giornalieri nascosti. Il limite settimanale si legge per giorno lavorativo.

GLM (z.ai) mostra i **Crediti 5 ore** e i **Crediti settimanali** del Coding Plan, due finestre di durata fissa (nessun mese di calendario), lette come quelle di Codex: la finestra di 5 ore in ore, la settimanale per giorno lavorativo, con i crediti usati sul totale del piano sotto la percentuale. I crediti di 5 ore si azzerano 5 ore dopo il primo uso nella finestra; quelli settimanali ogni 7 giorni dall'abbonamento, qualunque sia l'uso.

Mistral mostra le finestre **API (mensile)** e **Vibe (mensile)** del piano — due quote separate (quella API conta le API e gli strumenti di coding, quella Vibe il client Mistral Vibe) — e una finestra **Vibe settimanale** quando il piano ce l'ha; una finestra **5 ore** compare quando Mistral la comunica. Ogni finestra mensile è un ciclo di fatturazione di un mese, con la data di reset comunicata da Mistral. Quando il piano unisce le due quote, al posto delle due viene mostrata una sola finestra **API + Vibe unite (mensile)**. Una finestra che Mistral segna come non inclusa non produce alcuna riga, e una finestra interna senza reset resta nascosta finché Mistral non ne comunica uno. Il pay-as-you-go, quando è attivo sul piano, fattura a consumo l'uso oltre la quota inclusa: AIpermiler mostra solo le quote incluse, nessuna finestra di pay-as-you-go viene calcolata.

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

### Offerte sulla quota

Quando il provider annuncia un moltiplicatore di quota (per esempio «2x»), la finestra mostra nel widget un piccolo contrassegno accanto al suo nome: **2×**, oppure **fino a 2×** per un'offerta «fino a N», con la sua fine quando c'è spazio («fino al 4 gen»; con l'orario quando finisce oggi o domani). Passandoci sopra con il mouse sul nome si vede l'etichetta dell'offerta, la sua fine e cosa significa: finché dura, la quota vale il doppio, quindi il budget giornaliero è più basso. Nella vista compatta si vede solo il contrassegno breve. Un'offerta «fino a» conta come il fattore pieno. Lo stesso contrassegno appare sulla riga della finestra nell'elenco sopra il valore principale.

Finché un'offerta è in corso su una finestra, il budget giornaliero in percentuale è più basso — diviso per il fattore, perché lo stesso lavoro sposta la percentuale più lentamente — e torna su quando l'offerta finisce. Le offerte che il provider espone sono mostrate in automatico. Per una che annuncia ma non espone, inseriscila a mano in Impostazioni → Account → l'account → **Offerte**: etichetta, fattore, le finestre che copre (caselle con gli stessi nomi del widget), inizio e fine (data e ora locali, entrambe facoltative). Esempio: etichetta «Weekend 2x», fattore 2, sul limite settimanale, da venerdì alle 18:00 a domenica alle 23:00. Le offerte finite spariscono dall'elenco da sole.

Una finestra per cui l'app non ha un nome (una finestra extra) mostra l'etichetta del provider, con il suo valore e il suo reset quando sono noti, e nessuna metrica di pacing.

### Valore principale

La percentuale di quota usata e, sotto, il valore assoluto quando il provider lo fornisce (per esempio i crediti AI di Copilot, i crediti GLM, il credito extra di Claude in USD) e la data di rinnovo.

Quando l'ultima lettura di un account non è riuscita, il suo valore è in grigio, la sua tab mostra ⚠ e la riga sotto dice "dato non aggiornato", con l'ora dell'ultimo aggiornamento riuscito e il motivo. L'app tiene gli ultimi valori e riprova al prossimo aggiornamento. Subito dopo un riavvio del servizio di AIpermiler la riga dice invece "aggiornamento in corso": nulla è andato storto, il servizio non ha ancora riletto l'account. Quando il servizio di AIpermiler non è attivo, il widget mostra solo i valori delle quote, letti direttamente, e la riga dice che il servizio non è attivo: ritmo, budget, grafico e consigli vengono dal servizio.

### Consumo istantaneo

A che velocità stai usando la quota in questo momento, in % della quota all'ora.

- **Come si calcola**: quanto è salito il consumo nell'ultima ora circa di letture; dopo il reset di una finestra, dalla prima lettura successiva al reset. Mentre il consumo sale il servizio di AIpermiler interroga il provider ogni 5 minuti, altrimenti all'intervallo scelto nelle Impostazioni (30 minuti di default).
- **Target** (la tacca bianca): la quota oraria uniforme sulle ore lavorative del periodo; quando sei indietro, il ritmo più basso che ti porta esattamente al 100% al reset. Non sale mai perché il reset è vicino.
- **Limite** (mostrato dopo il target quando è più alto, per esempio `0,57%/h · target 0,57%/h · limite 331%/h`): il ritmo più veloce che non esaurisce la quota prima del reset. È un tetto, non un ritmo da seguire: vicino al reset diventa molto grande mentre il target resta uguale.
- **Come leggerlo**: la tacca è sempre a metà. Le tacche leggere segnano metà del target (a sinistra) e il doppio (a destra), e l'estremità destra vale quattro volte il target o più. La barra diventa rossa sopra il target. Un picco breve va bene; una barra rossa per ore è il segnale da tenere d'occhio.
- **Frecce sullo sfondo**: mostrano dove sta andando il tuo ritmo. `>>>` indica che sta accelerando, `<<<` che sta rallentando: il ritmo dell'ultima ora confrontato con la stessa misura di 30 minuti prima, oltre il rumore delle letture. Occupano tutta la barra e spariscono quando il ritmo è stabile, in attesa di abbastanza letture o quando l'ultima lettura non è riuscita. Con le [animazioni della finestra](#animazioni-della-finestra) disattivate, o con la riduzione del movimento del sistema, restano ferme.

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

Quanto hai usato oggi rispetto al **budget di oggi**: quello che restava stamattina, diviso per i giorni lavorativi fino al reset (oggi compreso), per la quota di oggi (metà in una mezza giornata). Resta fisso per tutta la giornata, a meno che la quota si azzeri durante il giorno: da quel momento riparte dalla nuova quota piena.

Sotto: la quota che resta per giorno lavorativo da ora in poi, accanto a quella ideale, e quanto ti resta oggi o di quanto sei oltre.

### Ritmo e costanza

- **Ritmo**: il tuo ritmo medio dall'inizio del periodo, sui giorni lavorativi, rispetto al ritmo costante che usa tutta la quota entro il reset. 100% è in linea, 120% è il 20% più veloce, 80% più lento. Colorato come il valore principale, attorno al 100%. Nei primi due giorni lavorativi di un periodo poggia su pochissimo tempo, quindi dice *stima preliminare* e non si colora: un'ora intensa può valere qualche centinaio di punti percentuali.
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

### Insight locali (Claude Code)

Se li attivi su un account Claude, l'app legge le sessioni di Claude Code su questo computer (solo conteggi di token e nomi degli strumenti, mai il contenuto dei messaggi). Mostra quanta parte del tuo uso viene da contesti molto lunghi (oltre 150k) o da sessioni molto lunghe, e gli strumenti più usati. Mostra anche i token di output prodotti per ogni 1% di quota Claude usata. I token contano nel giorno di ogni risposta, subagent compresi. Le brevi sessioni che l'app apre per leggere le quote non vengono contate.

## Icona del tray

<p align="center"><img src="screenshots/usage-tray-it.png" alt="Cinque badge del tray con valori di esempio, ognuno con la sua etichetta: in linea in verde, avanti in arancione, indietro in blu, non aggiornato in grigio, e un allarme critico in rosso" width="776"></p>

[In linea](#colori-del-badge) · [Avanti](#colori-del-badge) · [Indietro](#colori-del-badge) · [Non aggiornato](#colori-del-badge) · [Allarme critico](#allarme-critico)

### Colori del badge

Il badge nel tray mostra un account e una finestra di limite come numero colorato (su macOS, testo accanto all'icona), sulla stessa scala del ritmo del widget. Il tooltip elenca tutti gli account.

| Badge | Significato |
|---|---|
| **In linea** | verde: sei in linea, oppure il periodo non è noto (dove il valore principale del widget resta neutro) |
| **Avanti** | arancione, poi rosso: sei avanti rispetto al ritmo |
| **Indietro** | blu, poi viola: sei indietro rispetto al ritmo |
| **Non aggiornato** | grigio: l'ultima lettura è fallita |

### Scegliere la vista

Scegli **Disattivato**, **Auto** o un **account · finestra** dal menu del tray o da Impostazioni → Aspetto. Auto segue la finestra critica dell'ultimo account il cui utilizzo è aumentato, resta fermo durante l'inattività e parte dall'utilizzo più alto. Il pannello resta sulla vista che stai leggendo. Un clic su un account o una finestra del pannello cambia solo il pannello, in ogni modalità; in Manuale, scegliere una vista dal tray o dalle Impostazioni porta il pannello su quella vista. Se l'account manuale è disabilitato o la finestra scompare, la voce selezionata è disabilitata e compare temporaneamente il valore Auto; la preferenza ritorna quando disponibile. Chiudendo il widget l'app resta nel tray; *Esci* è nel suo menu.

### Allarme critico

Con **Avvisi critici** attivo (predefinito), ogni altra vista che al ritmo attuale si esaurisce prima del suo reset (la stessa della notifica di eccesso) compare a turno con il suo uso, dalla più alta, tra un badge normale e l'altro ogni 2 secondi in rosso (`!95`, oppure `100`; macOS `!95%`), indipendentemente dalle animazioni della finestra. Disattivare il badge disattiva anche gli avvisi.

## Impostazioni

| Sezione | Cosa puoi impostare |
|---|---|
| **Account** | aggiungere, connettere, disconnettere (cancella dal keyring il token Copilot o la chiave GLM/Mistral), attivare/disattivare; per account: nome, calendario di lavoro (spento su un account nuovo, quindi conta ogni giorno; attivalo per misurare il ritmo solo sui giorni lavorativi; la tabella lo mostra sotto il nome dell'account), giorno di rinnovo se il provider non lo comunica; offerte sulla quota inserite a mano (per un moltiplicatore che il provider annuncia ma non espone); binario di Claude Code e insight locali; binario di Codex; dominio, ambito e autenticazione Copilot; chiavi API GLM e Mistral |
| **Aspetto** | lingua, stile della finestra (chiaro, scuro, trasparente), intervallo del grafico (7 o 30 giorni), intervallo di aggiornamento, colore d'accento, cosa mostra l'icona del tray e i suoi avvisi critici, sempre in primo piano, animazioni della finestra (attive di default) |
| **Notifiche** | notifiche sul ritmo: **Off**, **Solo eccesso** o **Tutte** (predefinito) |
| **Servizio** | il servizio di AIpermiler, che legge i tuoi account in background: installarlo (poi parte quando accedi, solo per il tuo utente, senza diritti di amministratore), avviarlo, fermarlo, disinstallarlo, avvio all'accesso sì o no. Finché non è avviato, un avviso in alto offre Installa o Avvia, e gli account diventano modificabili appena parte. L'AppImage non può installarlo (gira da una cartella temporanea): all'avvio avvia automaticamente il core incluso quando nessun servizio è in esecuzione (#490), e lo ferma all'uscita; per averlo all'accesso installa il pacchetto `.deb` o l'archivio del core |
| **Aggiornamenti** | versione installata, controllo manuale e automatico; **Guida** apre questa pagina su GitHub, nella lingua dell'interfaccia |
| **Diagnostica** | segnalazione automatica di un cambio di formato del provider; file di report di diagnosi |

### Animazioni della finestra

Le animazioni della finestra fanno risplendere e lampeggiare ogni 10 secondi i valori rossi quando l'account visualizzato ha una quota a rischio o esaurita (in vista compatta, il nome dell'account sotto il valore), cifre scorrevoli quando cambia la percentuale principale e un segmento nel colore d'accento attorno alla finestra durante ogni aggiornamento, avviato dal widget, dal timer, dal tray o dalle Impostazioni. Le sezioni del consiglio e degli insight locali si aprono e chiudono con una breve sfumatura e uno scorrimento; lo stesso effetto accompagna il passaggio fra vista compatta e completa, con la freccia rivolta in alto nella compatta e in basso nella completa. Disattivandole i cambi di vista sono immediati, i valori rossi restano illuminati senza lampeggio e le frecce di consumo restano ferme, e ruota solo l'icona di aggiornamento. Con la preferenza di sistema per ridurre il movimento non si muove nulla: l'aggiornamento usa un'icona attenuata con tooltip «Aggiornamento…». Le frecce di consumo in movimento usano sempre un po' di CPU: per evitarlo basta disattivare le animazioni. Gli effetti si fermano a finestra nascosta o ridotta a icona; il tray alterna i valori solo in presenza di un avviso critico.

## Notifiche

Seguono il ritmo, non una percentuale fissa. Scegli quante in Impostazioni → Notifiche: **Off**, **Solo eccesso** (le prime tre qui sotto) o **Tutte** (predefinito).

- **Si esaurisce prima del reset**: quando il previsionale arriva al 115%, "al ritmo attuale Claude · 7 giorni si esaurisce gio 6 nov, prima del reset di sab 8 nov"; sulla finestra a 5 ore con l'ora ("si esaurisce alle 12:40, prima del reset delle 14:00"). Di nuovo a 125%, 135%… su un limite settimanale o mensile al massimo una volta al giorno, sulla finestra a 5 ore a ogni scalino; quando il previsionale scende sotto il 115% si riparte da capo. Non finché il previsionale è preliminare.
- **Quasi esaurita**: una volta per limite e periodo, quando arriva al 98%, finestra a 5 ore compresa: "la quota è quasi finita. Fermati a un buon punto e, se serve, fatti preparare un prompt per continuare la sessione in un altro modo."
- **Ritmo di oggi**: quando il consumo di oggi supera 1,5 volte il budget di oggi, una volta al giorno per account. Ti avvisa il giorno in cui le cose si mettono male, quando c'è ancora tempo per correggere.
- **Quota inutilizzata** (solo Tutte): una volta per periodo, quando sono passati tre quarti dei giorni lavorativi di un limite settimanale o mensile e il previsionale è sotto l'80%: "ancora 50% disponibile; a questo ritmo circa il 21% resterà inutilizzato al reset". Mai sulla finestra a 5 ore, che avviserebbe ogni poche ore, anche di notte.
