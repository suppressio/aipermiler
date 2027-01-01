🌐 [English](PACING.md) | **Italiano**

# Il modello di pacing

> Il modello dietro ogni numero che widget, grafico, notifiche e consigli mostrano: definizioni, casi limite, invarianti, stato e tabelle di esempi. È **indipendente dal codice**: quando codice e documento non concordano, il documento è l'intento e il codice è il bug (i disallineamenti trovati prima del refactoring, #75, sono al §9, ognuno corretto o tenuto come voluto). Le tabelle di esempi diventano i test a tabella della issue successiva.
>
> Stato: **bozza da rivedere** (#74). Con questo documento il codice non cambia.

---

## 0. Convenzioni

- **Punti percentuali di quota** (`pp`): ogni quantità di quota è una percentuale del totale della finestra, 0-100 (una finestra oltre il limite può superare 100). Una finestra `count` con totale viene prima normalizzata (`used / total × 100`); senza totale non ha utilizzo né pacing.
- **Unità**: `pp` (quota), `pp/unit` (per unità lavorativa), `pp/h` (per ora), `h` (ore), `unit` (unità lavorative, §2).
- **Arrotondamento**: un valore si salva a precisione piena e si arrotonda **solo per mostrarlo**, in snapshot, mai per usarlo in un altro calcolo (invariante I-4). Le tabelle mostrano il risultato arrotondato; le formule usano quello esatto.
- **Tempo**: tutti i giorni sono giorni di calendario **locali** (`YYYY-MM-DD` in ora locale), mai UTC.
- **`now`** è sempre un argomento: il modello non ha un orologio nascosto.
- **Scenario S**, usato da ogni tabella salvo diversa indicazione: orario lunedì-venerdì giorni interi (sabato e domenica liberi), `hoursPerDay = 8`, ciclo di fatturazione **[2026-10-01, 2026-11-01)**, `now` = **martedì 2026-10-20 10:00**, 3 ore di lavoro osservate oggi, nessun ritmo recente salvo indicazione. In S: il periodo ha **N = 22** unità lavorative (ottobre 2026 ha 22 giorni feriali), la quota equa è **s = 100 / 22 = 4,545 pp/unit** (0,568 pp/h su giorni da 8 h), 13 unità sono passate prima di oggi, oggi è un giorno intero (1 unità) di cui 0,375 trascorso (3 h / 8 h), quindi trascorse **E = 13,375**, rimanenti **R = 8,625**, e **U = 9** contando oggi per intero.

---

## 1. Tipi di finestra

Un provider espone una o più **finestre di quota** di un account. Il tipo decide quali quantità esistono.

| Tipo (`periodType`) | Esempio | Periodo | Reset | Quantità a giorni (§3.2-3.8) | Quantità a ore (§3.9-3.10) |
|---|---|---|---|---|---|
| **Ore mobili** (`rolling-hours`) | finestra da 5 ore di Claude/Codex | `periodLength` ore che terminano a `resetsAt` | `resetsAt` | **nessuna** (un «giorno» attraversa più reset) | tutte |
| **Giorni mobili** (`rolling-days`) | finestra settimanale di Claude/Codex | `periodLength` giorni che terminano a `resetsAt` | `resetsAt` | tutte | target, ritmo istantaneo |
| **Ciclo di fatturazione** (`billing-cycle`, durata nota) | quote mensili Copilot, `spend`/`extra_usage` Claude | `periodLength` mesi che terminano al reset | `resetsAt` della finestra, altrimenti `subscriptionRenewsAt` del provider, altrimenti il giorno del mese manuale | tutte | target, ritmo istantaneo |
| **Ciclo di durata ignota / crediti una tantum** (`periodLength = null`) | crediti riconosciuti solo dalla forma del valore | **inizio ignoto** | `resetsAt` proprio, se c'è | nessuna: solo i giorni al reset | solo ritmo istantaneo (nessun target, I-6) |

Una finestra senza data di reset e senza modo di ricavarla non ha alcuna quantità prospettica (§5, E6).

**Periodo.** `[start, end)` dove `end` è il reset e `start = end − periodLength` (ore, giorni o mesi di calendario). **Ore mobili e giorni mobili conservano i timestamp esatti**; un giorno mobile vale 24 ore. **I limiti dei cicli di fatturazione sono troncati al giorno locale** per contare le unità lavorative (§2), inclusa la parte di oggi già lavorata. Le finestre mobili richiedono il proprio `resetsAt`: rinnovo del provider e giorno manuale sono ripieghi solo per i cicli di fatturazione.

---

## 2. Tempo: calendario e lavoro

**D-2.1 Unità del giorno** `u(d)` ∈ {1, 0,5, 0} — giorno intero, mezzo, libero, dall'orario dell'account; **ogni giorno vale 1 con l'orario disattivato**. Dominio: un giorno di calendario locale.

**D-2.2 Unità lavorative tra** `W(a, b) = Σ u(d)` per i giorni locali `d` in `[a, b)`; `0` se `b ≤ a`. Per i cicli di fatturazione il totale del periodo è `N = W(start, end)`. Per i giorni mobili si usa `Wᵣ(a, b) = Σ u(d) × durata([a, b) ∩ d) / durata(d)` sui giorni locali sovrapposti (`durata(d)` è 24 h, oppure 23 o 25 h nei giorni del cambio dell’ora legale, così un giorno non conta mai più di `u(d)`, I-8), con `0` se `b ≤ a`; quindi `N = Wᵣ(start, end)`. Con orario disattivato `u(d) = 1`; con orario attivo giorni interi, mezzi e liberi mantengono i propri pesi, anche nei primi e ultimi giorni parzialmente sovrapposti.

**D-2.3 Unità trascorse oggi** `e` **per i cicli di fatturazione e i giorni mobili** (la parte di oggi già lavorata), dominio `[0, u(oggi)]`:
- orario attivo: `0` finché oggi non si è vista attività; poi `min(u(oggi), max(2 h, lavorate) / hoursPerDay)` dove *lavorate* = ultimo aumento − prima attività del giorno (§3.1); `0` in un giorno libero senza attività (un giorno libero con attività pesa quanto si è lavorato, D-2.8);
- orario disattivato: frazione del giorno di calendario trascorsa (`10:00` → 0,4167), sulla durata reale di quel giorno (23 o 25 ore nei giorni del cambio dell’ora legale, così `e` non supera mai 1).

Per i cicli di fatturazione D-2.4-D-2.6 valgono con `oggi` dentro il periodo, `start ≤ oggi < end` (giorni locali). Per i giorni mobili valgono con `start ≤ now < end` (istanti esatti). Fuori: **prima dell'inizio** `E = 0`, `R = U = N`; **dalla fine in poi** `E = N`, `R = U = 0`.

**D-2.4 Unità trascorse** `E = W(start, oggi) + e`.

**D-2.5 Unità rimanenti** `R = (u(oggi) − e) + W(oggi + 1, end)`. Invariante: `E + R = N` (I-8). Per i giorni mobili `E = Wᵣ(start, max(start, oggi)) + e` e `R = Wᵣ(max(start, oggi), end) − e` (#438), con `e` come in D-2.3: con l’orario attivo l’intervallo di attività con il minimo di 2 ore, `0` finché non si è vista attività, limitato alla parte di oggi dentro la finestra `Wᵣ(max(start, oggi), min(end, oggi + 1))`; con l’orario disattivato la sovrapposizione pesata trascorsa oggi, `Wᵣ(max(start, oggi), now)`.

**D-2.6 Unità da oggi** `U = u(oggi) + W(oggi + 1, end)` — oggi contato per intero (`R` con `e = 0`). Si usa dove serve un numero fisso per il giorno (budget di oggi, quota ridistribuita). Per i giorni mobili `U = Wᵣ(max(start, oggi), end)`: conta solo la parte di oggi dentro la finestra e `U` rimane fisso durante quel giorno.

**D-2.7 Ore lavorative rimanenti** `H = R × hoursPerDay`, anche con l'orario disattivato (ogni giorno è allora un giorno lavorativo di `hoursPerDay` ore). Solo dove una finestra si legge in ore (§3.9) `H = ore di calendario al reset`.

**D-2.8 Giorno libero con attività** (#438): un giorno libero in cui la quota è stata usata pesa quanto si è lavorato, come un giorno lavorativo: `u(d) = min(1, max(2 h, lavorate) / hoursPerDay)`, con *lavorate* l’intervallo di attività del giorno (D-3.3). Un giorno libero senza attività resta 0. Vale per ogni finestra a giorni, cicli di fatturazione e giorni mobili, per oggi e per i giorni passati del periodo (nei giorni mobili la parte del giorno dopo l’inizio della finestra, D-2.2). Pesano solo i giorni già visti: i giorni liberi futuri restano 0. Di un giorno passato si conserva solo il delta giornaliero, non i campioni: conta come attività se è salito oltre 0,05 pp (da 0 in un giorno di reset, D-3.35) e le sue *lavorate* valgono 0, quindi vale il minimo di 2 ore. `N`, `E` e `R` crescono insieme, quindi `E + R = N` (I-8) resta valido, e la quota uniforme, il segnaposto ideale e la soglia di sotto-uso seguono. Con l’orario disattivato ogni giorno vale già 1.

| # | Input | Atteso |
|---|---|---|
| T-1 | lun-ven, [lun 10-05, lun 10-12) | W = 5 |
| T-2 | idem, venerdì `half` | W = 4,5 |
| T-3 | idem, orario disattivato | W = 7 |
| T-4 | b ≤ a | W = 0 |
| T-5 | S | N = 22, s = 4,545, E = 13,375, R = 8,625, U = 9 |
| T-6 | S, ancora nessuna attività | e = 0, E = 13, R = 9 |
| T-7 | S, attività ma solo 0,5 h lavorate | e = 2/8 = 0,25 (minimo di 2 h) |
| T-8 | S, 12 h di intervallo di attività | e = 1 (limitato all'unità del giorno) |
| T-9 | S di sabato 10-24 10:00 | e = 0, E = 17, R = 5, U = 5 |
| T-10 | S con orario disattivato (N = 31) | e = 10/24 = 0,4167, E = 19,4167, R = 11,5833, H = 92,67 h |
| T-11 | `now` prima dell'inizio del periodo | E = 0, R = N |
| T-12 | `now` dopo la fine del periodo | E = N, R = 0 |
| T-13 | S, venerdì 10-30 17:00, 7,9 h lavorate | e = 0,9875, R = 0,0125, H = 0,1 h |
| T-14 | S con `now` = lunedì 11-02 09:00, nessuna attività (ciclo finito, reset nuovo non ancora letto) | E = 22, R = 0, U = 0 |
| T-15 | HYP#78, 7 giorni mobili [mer 2026-10-14 23:00, mer 10-21 23:00), ora sab 10-17 18:38, orario disattivato | N = 7, E = 4058/1440 ≈ 2,82, R = 6022/1440 ≈ 4,18, U = 119/24, e = 1118/1440 |
| T-16 | stessa finestra, lun-ven interi, ora ven 10-16 12:00, 4 h lavorate | N = 5, E = 37/24, R = 83/24, U = 95/24, e = 0,5 |
| T-17 | stessa finestra, lun-ven interi, ora sab 10-17 18:38 (giorno libero dentro la finestra) | N = 5, E = 49/24, R = U = 71/24, e = 0 |
| T-18 | come T-16, venerdì mezzo, 0,5 h lavorate (minimo di 2 h) | N = 4,5, E = 31/24, R = 77/24, U = 83/24, e = 0,25 |
| T-19 | 7 giorni mobili [mer 10-14 00:00, mer 10-21 00:00), ora sab 10-17 18:38, orario disattivato | N = 7, E = 5438/1440, R = 4642/1440, U = 4 |
| T-20 | 7 giorni mobili [mer 10-14 01:00, mer 10-21 01:00), ora sab 10-17 18:38, orario disattivato | N = 7, E = 5378/1440, R = 4702/1440, U = 97/24 |
| T-21 | caso GLM (#438): 7 giorni mobili [dom 2026-12-06 02:07, dom 12-13 02:07), lun-ven × 8 h, domenica usata (minimo di 2 h), ora lun 12-07 02:45, oggi usato (minimo di 2 h) | N = 5 + 0,25 × 1313/1440, E = 0,25 × 1313/1440 + 0,25, R = N − E, U = 5, e = 0,25; con x = 19,8 il ritmo è 217%, non 850% |
| T-22 | come T-21, 5 h lavorate la domenica | N = 5 + 0,625 × 1313/1440, E = 0,625 × 1313/1440 + 0,25, U = 5, e = 0,25 |
| T-23 | S, sab 10-24 10:00, 3 h lavorate oggi (giorno libero con attività) | N = 22,375, E = 17,375, R = 5, U = 5,375, e = 0,375, H = 40 h |
| T-24 | S, lun 10-26 10:00, nessuna attività oggi, attività sab 10-24 | N = 22,25, E = 17,25, R = U = 5, e = 0 |
| T-25 | come T-21 con l’orario disattivato | N = 7, E = 1313/1440 + 165/1440, e = 165/1440: oggi resta la frazione di calendario |

---

## 3. Quantità

### 3.1 Usato, rimanente, attività di oggi

- **D-3.1 Usato** `x` (pp): l'utilizzo normalizzato della finestra adesso. Non limitato: 103 resta 103.
- **D-3.2 Rimanente** `rem = max(0, 100 − x)` (pp).
- **D-3.3 Intervallo di attività di oggi**: i campioni del giorno locale si confrontano con il precedente (il primo con la base del giorno `x₀`, §7); un aumento **sopra 0,05 pp** è attività, un calo è un reset, non attività. `start` = il campione prima del primo aumento (o il primo aumento stesso se è il primo campione del giorno); `end` = l'ultimo aumento; `start` anticipa alla prima sessione locale di Claude Code del giorno se è più presto. Nessun aumento → nessun intervallo. Ore lavorate = `end − start`.

| # | Input | Atteso |
|---|---|---|
| A-1 | base 57,00, campioni 09:00 57,00, 10:00 57,03 | nessun intervallo (aumento 0,03 ≤ 0,05) |
| A-2 | base 57,00, campioni 09:00 57,00, 10:00 58,00, 12:30 59,00 | start 09:00, end 12:30, lavorate 3,5 h |
| A-3 | base 57,00, primo campione del giorno 10:00 58,00 | start = end = 10:00, lavorate 0 h (vale il minimo di 2 h tramite D-2.3) |
| A-4 | base 57,00, campioni 09:00 57,00, 10:00 3,00 (reset) | nessun intervallo |
| A-5 | come A-2 e una sessione Claude Code iniziata alle 08:15 | start 08:15, lavorate 4,25 h |
| A-6 | normalizzazione: count 150/300; count senza totale; percentuale 37,5 | 50; nessuna; 37,5 |

### 3.2 Ritmo ideale

**D-3.4 Quota equa** `s = 100 / N` (pp/unit); la quota di un giorno è `s × u(giorno)`. Dominio: `N > 0`, altrimenti indefinita (niente pacing). Con le offerte: `s = 100 / N'`, `u'(giorno)` (§3.19, D-3.37, D-3.39).
**D-3.5 Ritmo orario ideale** `s_h = s / hoursPerDay` per le finestre a giorni; `100 / periodLength` per le ore mobili (5 h → 20 pp/h). Con le offerte: `100 /` ore ponderate della finestra (§3.19).
**D-3.29 Uso ideale adesso** `x* = 100 × E / N` (pp) per le finestre a giorni: dove sarebbe adesso la quota usata alla quota pari (HYP#65); `100 × (1 − hoursLeft / periodLength)` per le ore mobili. Con le offerte: `x* = 100 × E' / N'`; per le ore mobili `100 ×` ore ponderate trascorse `/` ore ponderate della finestra (§3.19). `0` all'inizio del periodo (`E = 0`), `100` al reset. Non definito (niente tacca, niente colore rispetto all'ideale) quando `N ≤ 0`, l'inizio del periodo è sconosciuto o il reset manca o è già passato (I-6). È l'ideale del colore del valore principale e della tacca sulla sua barra (§3.18).

| # | Input | Atteso |
|---|---|---|
| IU-1 | S | x* = 100 × 13.375 / 22 = **60.80** |
| IU-2 | S il gio 10-01 alle 09:00, nessuna attività (E = 0) | x* = 0 |
| IU-3 | S, ven 10-30 alle 17:00, 7.9 h lavorate (R = 0.0125) | x* = 100 × 21.9875 / 22 = 99.94 |
| IU-4 | finestra di 5 ore, 2 h rimaste | x* = 60 |
| IU-5 | finestra di 5 ore, 5 h rimaste (appena resettata) | x* = 0 |
| IU-6 | E9, inizio del periodo sconosciuto | — |
| IU-7 | E5, reset passato | — |

### 3.3 Indice di efficienza

**D-3.6** `idx = s / (x / E)` — ritmo ideale sul ritmo medio effettivo del periodo; > 1 consuma meno del previsto, < 1 di più. Cumulativo dall'inizio del periodo, nessuna miscela. Nullo con `x < 0,1` (rumore), `N ≤ 0` o `E ≤ 0`. Non per le ore mobili. Non più mostrato da HYP#67, che lo sostituisce con D-3.30 (il servizio lo invia ancora, per le app più vecchie). Con le offerte: `N'`, `E'` al posto di `N`, `E` (§3.19).

**D-3.30 Ritmo percentuale** `π = 100 × (x / E) / s = 100 × x / x* = 100 / idx` (%): il ritmo medio effettivo del periodo come quota di quello ideale, nella stessa direzione di tutto il resto: 100 sull'ideale, sopra 100 più veloce, sotto 100 più lento (HYP#67). Nullo dove lo è `idx`. Con le offerte: `π = 100 × x / x*`, con `x*` di D-3.29 (§3.19). Colorato sulla scala del ritmo con ideale 100 (§3.18), tranne quando è preliminare (§3.13), come il previsionale.

### 3.4 Ritmo recente e ritmo misto

**D-3.7 Ritmo recente** `p_r` (pp/unit): sugli ultimi 3 giorni lavorativi **completati** dello storico (oggi escluso, giorni liberi senza attività e di reset saltati): `Σ delta / Σ u`. Con le offerte: `Σ work(d)/f0 / Σ u(d)`, il lavoro in punti percentuale di oggi sulle unità reali (§3.19, D-3.38). Nullo con meno di 2 giorni utilizzabili. Su una finestra di giorni mobili la `u` di un giorno è solo la sua parte dentro la finestra, `Wᵣ(max(start, d), d + 1)` (D-2.2): il giorno in cui la finestra è iniziata pesa le ore rimaste dopo l'inizio, un giorno prima dell'inizio pesa 0 ed è saltato (HYP#78). I cicli di fatturazione mantengono giorni interi, come senza un inizio noto.

| # | Input | Atteso |
|---|---|---|
| RP-1 | finestra T-15 [mer 14/10 23:00, mer 21/10 23:00), ora sab 17/10 18:38, orario disattivato; delta giornalieri 14/10 0, 15/10 12, 16/10 9 | u(14/10) = 1/24: `p_r` = 21 / (1/24 + 2) = 504/49 ≈ 10,29 (a giorni interi 21 / 3 = 7) |
| RP-2 | stessa finestra; delta 13/10 5, 14/10 0, 16/10 9 (nessun punto il 15/10) | il 13/10 è prima dell'inizio, saltato: `p_r` = 9 / (1/24 + 1) = 216/25 = 8,64 (a giorni interi 14 / 3 ≈ 4,67) |

**D-3.8 Ritmo misto** `p = (x / E + p_r) / 2` (solo `x / E` se `p_r` è nullo; solo `p_r` se `E = 0`; nullo se nessuno dei due esiste). Con le offerte la media del periodo è `X'/E` con il vero `E` (§3.19, D-3.38): `p = (X'/E + p_r) / 2`. È l'unico ritmo usato da proiezione, autonomia e verdetto.

### 3.5 Proiezione al reset e autonomia

**D-3.9 Proiezione** `proj = x + p × R` (pp), **non limitata a 100** (227% dice di quanto il ritmo porta oltre). Con le offerte: `proj = x + p × R'` (§3.19). Senza ritmo → `x`.
**D-3.10 Autonomia** `a = (100 − x) / p` unità lavorative, `0` se `x ≥ 100`, `∞` se `p ≤ 0` o ignoto. Con le offerte: le unità lavorative **reali** fino a che `x` non arriva a 100 al ritmo `p`, camminando i pesi in avanti da adesso, oltre il reset con l'ultimo peso (§3.19, D-3.39); allora `a < R` mantiene il suo significato. Si confronta con il tempo rimasto `R`.

### 3.6 Ritmo e tendenza istantanei, tetto, target (il misuratore)

**D-3.11 Ritmo istantaneo** `v` (pp/h): dall'ultimo campione a o prima di `now − 1 h` (ma non più vecchio di `now − 2 h`; altrimenti il campione più vecchio dell'ultima ora) al più recente, `(x_new − x_old) / ore`. Con le offerte ogni incremento tra due campioni conta `× fattore del campione più recente / f0` (§3.19, D-3.39). Quando `used` scende dentro quell'intervallo (un reset), il ritmo riparte dal primo campione dopo l'ultimo calo: i campioni precedenti non sono confrontati (fino al #361 il delta negativo era limitato a 0, quindi il misuratore leggeva 0 per circa un'ora dopo ogni reset mentre il consumo continuava). Nullo con meno di 2 campioni nell'intervallo o meno di 5 minuti tra loro.
**D-3.12 Tetto** `C = rem / H` (pp/h) — il ritmo più veloce che non esaurisce la quota prima del reset, sulle ore effettivamente lavorabili (D-2.7; ore di calendario per le ore mobili e quando non resta tempo lavorativo). Con le offerte: `C = rem / H'`, e per le ore mobili `rem /` ore ponderate rimaste (§3.19). `0` se `rem = 0`.
**D-3.13 Target** `T = min(C, s_h)` — ciò con cui il misuratore confronta `v`. È il tetto quando l'utente è indietro (`C < s_h`: rallentare) e la quota oraria equa altrimenti: **il target non supera mai il tetto e non cresce mai perché il reset si avvicina** (I-1, I-2). Indefinito (il misuratore mostra `v` senza target) quando l'inizio del periodo è ignoto (`s_h` ignoto, I-6) o il reset manca o è già passato.
**D-3.14 Posizione sul misuratore** `g(v, T)`: `0` se `v ≤ 0`; `1` se `T ≤ 0`; altrimenti `0,5 + log₂(v / T) / 4` limitato a `[0,02, 1]` (target a metà, ½× a un quarto, 2× a tre quarti, ≥ 4× in fondo).

| # | Input | Atteso |
|---|---|---|
| G-1 | campioni 10:00 40,0, 10:30 41,0, 11:00 42,5; ora 11:00 | v = 2,5 pp/h (ancora 10:00) |
| G-2 | campioni 10:50 40,0, 11:00 40,2; ora 11:00 | v = 1,2 pp/h (nessuna ancora, il più vecchio nell'ora) |
| G-3 | campioni 10:56 40,0, 11:00 40,2 | v = nullo (< 5 min) |
| G-4 | campioni 08:30 40,0 (vecchio di 2,5 h), 10:50 41,0, 11:00 41,2 | ancora troppo vecchia: v da 10:50 → 1,2 pp/h |
| G-5 | campioni 10:00 40,0, 10:50 3,0 (reset), 11:00 3,5 | v = 3 pp/h (ancora 10:50, il primo campione dopo il reset: 0,5 in 10 min; 40,0 non è confrontato) |
| G-14 | campioni 10:00 40,0, 10:56 3,0 (reset), 11:00 3,5 | v = nullo (meno di 5 minuti dal reset) |
| G-15 | campioni 10:00 40,0, 11:00 3,0 (reset) | v = nullo (nessun secondo campione dopo il reset; 0 prima del #361) |
| G-16 | campioni 17:56 97,0, 18:06 2,0 (reset), 18:56 15,0; ora 18:56 | v = 15,6 pp/h (ancora 18:06; 97,0 darebbe 0 fino alle 19:06: #361) |
| G-17 | campioni 10:00 40,0, 10:20 3,0 (reset), 10:40 30,0, 10:45 1,0 (reset), 11:00 6,0 | v = 20 pp/h (ancora 10:45, dopo l'ultimo reset) |
| G-6 | S, x = 60 | rem = 40, H = 69 h, C = 0,580, s_h = 0,568, **T = 0,57** |
| G-7 | S, x = 40 (avanti) | C = 0,870, T = s_h = 0,57 (mai sopra la quota equa) |
| G-8 | S, x = 80 (indietro) | C = 0,290, T = 0,29 |
| G-9 | finestra da 5 ore, 0 usato, 5 h al reset | C = 20, s_h = 20, T = 20 |
| G-10 | finestra da 5 ore, x = 67, 2 h al reset | C = 16,5, s_h = 20, T = 16,5 |
| G-11 | S, x = 100 | rem = 0, C = 0, T = 0; misuratore: 0 se v = 0, 1 se v > 0 |
| G-12 | S, x = 66,9, venerdì 10-30 17:00 (H = 0,1 h) | C = 331, **T = 0,57** (vedi §8, #72) |
| G-13 | g(5, 10) / g(10, 10) / g(20, 10) / g(40, 10) / g(0, 10) / g(0,1, 10) / g(5, 0) | 0,25 / 0,5 / 0,75 / 1 / 0 / 0,02 / 1 |

**D-3.28 Tendenza istantanea** (le frecce del misuratore, #132, approccio su #302): `Δ = v(now) − v(now − 30 min)` (pp/h), entrambi ritmi istantanei secondo D-3.11 dai campioni com'erano in quel momento (i campioni successivi sono ignorati), entrambi nello stesso `f0` (§3.19). Ogni ritmo copre `h` ore, dalla sua ancora al suo campione più recente; i valori interi rendono ogni ritmo incerto fino a 1 punto sul suo intervallo, quindi la soglia di rumore è `θ = 2 × (1/h₁ + 1/h₂)` pp/h (circa 4 pp/h con due ore piene, una regola per ogni finestra). **In accelerazione** quando `Δ > θ`, **in rallentamento** quando `Δ < −θ`, **stabile** altrimenti (nessuna freccia), per quanto veloce o lento sia il consumo. **Nessuna tendenza** (nulla) quando uno dei due ritmi è nullo (meno di 2 campioni o meno di 5 minuti: i primi 30 minuti dopo l'avvio dell'app, o nessun campione nelle ultime due ore), quando la lettura corrente non è fresca (un aggiornamento fallito mostra gli ultimi valori noti), o quando un reset cade dentro uno dei due intervalli (`used` scende tra due suoi campioni; l'intervallo com'è ancorato prima che D-3.11 riparta dopo il reset). Nessuna regola per i giorni liberi: la tendenza si misura solo dal consumo. Su una finestra lenta (7 giorni mobili, mensile) i passi di un punto restano sotto `θ`: la sua tendenza oraria non è misurabile, e non ci sono frecce.

| # | Input (ora 11:00) | Atteso |
|---|---|---|
| TR-1 | campioni 09:30 10, 10:00 16, 10:30 22, 11:00 28 | v₁ = 12, v₂ = 12, Δ = 0, θ = 4: **stabile** (veloce ma stabile) |
| TR-2 | campioni 09:30 10, 10:00 10, 10:30 11, 11:00 20 | v₁ = 10, v₂ = 1, Δ = 9 > 4: **in accelerazione** |
| TR-3 | campioni 09:30 0, 10:00 10, 10:30 20, 11:00 21 | v₁ = 11, v₂ = 20, Δ = −9 < −4: **in rallentamento** |
| TR-4 | finestra lenta, campioni 09:30 40, 10:00 40, 10:30 40, 11:00 41 | v₁ = 1, v₂ = 0, Δ = 1: **stabile** (un passo di un punto è rumore) |
| TR-5 | campioni 09:30 10, 10:00 10, 10:30 10, 11:00 14 | Δ = 4 = θ: **stabile** (la soglia stessa è stabile) |
| TR-6 | campioni 10:20 0, 10:30 1, 11:00 10 (appena iniziato) | v₁ = 15 su 40 min, v₂ = 6 su 10 min, Δ = 9, θ = 2 × (1,5 + 6) = 15: **stabile** |
| TR-7 | campioni 10:35 5, 10:45 6, 11:00 8 (primi 30 minuti) | v₂ nullo: **nessuna tendenza** |
| TR-8 | come TR-2, ma la lettura delle 11:00 non è fresca (aggiornamento fallito) | **nessuna tendenza** |
| TR-9 | campioni 08:00 10, 09:00 12, nessuno dopo (aggiornamenti falliti) | v₁ nullo: **nessuna tendenza** |
| TR-10 | campioni 09:30 50, 10:00 60, 10:30 70, 10:45 2 (reset), 11:00 12 | reset dentro l'intervallo di v₁: **nessuna tendenza** |
| TR-11 | campioni 09:30 80, 09:45 1 (reset), 10:00 2, 10:30 5, 11:00 20 | reset solo dentro l'intervallo di v₂: **nessuna tendenza** |
| TR-12 | come TR-2 di sabato 10-24 (giorno libero in S) | **in accelerazione** (nessuna regola per i giorni liberi) |

### 3.7 Budget di oggi

**D-3.15 Budget di oggi** `B = (100 − x₀) / U × u(oggi)` (pp) — ciò che restava all'**inizio** del giorno ripartito sulle unità lavorative da oggi in poi, per l'unità di oggi. Con le offerte: `B = (100 − x₀) / U' × u'(oggi)`, entrambe le medie sull'intero oggi, quindi `B` resta fisso quando un'offerta nota finisce durante il giorno (§3.19, OF-3). **Fisso per tutto il giorno**, salvo un reset durante il giorno (D-3.35). `x₀` è la base del giorno (§7). Indefinito (nullo) senza base, in un giorno libero, fuori dal periodo o con `U = 0`. In una finestra a giorni mobili `u(oggi)` è solo la parte di oggi dentro la finestra, `Wᵣ(max(start, oggi), min(end, oggi + 1))` (D-2.2, #329), come `U`: nel primo e nell'ultimo giorno, parziali, `B` è la quota di quelle ore, mai più di ciò che resta, e il grafico mostra per il giorno lo stesso budget oggi e quando è passato (D-3.23).
**D-3.16 Usato oggi** `used_today = x − x₀`, mai negativo; se il valore è sceso di **più di 1 pp** sotto la base nel giorno c'è stato un reset e `used_today = x` (il nuovo conteggio). Dopo un reset registrato nel giorno (D-3.35) `x₀` è 0, quindi `used_today = x` anche quando il nuovo conteggio supera la vecchia base. Entrambi i lati mantengono la **precisione piena**: un valore vivo non richiede arrotondamento prima del confronto con uno salvato. Si arrotonda solo quando si mostra il risultato, in snapshot. Un calo fino a 1 pp è rumore (un provider che ripiega su una percentuale intera), non un reset.
**D-3.35 Giorno di reset** (#509): la finestra si è azzerata durante il giorno quando, tra due letture fresche dello stesso giorno, è iniziato un nuovo periodo o il valore è sceso di più di **1 pp**; una lettura precedente a 0 non ha nulla da azzerare. Si registra nel punto del giorno (§7) e vale per il resto del giorno e quando il giorno è passato. La base fissata al mattino appartiene alla vecchia finestra, quindi da lì in poi `x₀ = 0` in `B`, in `used_today` e nel budget del giorno nel grafico, e il delta del giorno è nullo (D-3.21). È l'unico caso in cui `B` cambia durante il giorno. L'intervallo di attività (D-3.3) confronta ancora il primo campione del giorno con la base registrata: quel campione è stato letto prima del reset.
**D-3.17 Allarme di ritmo**: `used_today > 1,5 × B`, con `B > 0` — `B` di D-3.15, con le offerte quello ponderato (§3.19).

| # | Input | Atteso |
|---|---|---|
| B-1 | S, x₀ = 57, x = 60 | B = 4,78, used_today = 3 |
| B-2 | S, x₀ = 57,04, x = 57,0449 | used_today = 0,0049 (mostrato come 0,00; input e valori salvati restano esatti) |
| B-3 | S, x₀ = 40,0, x = 39,6 | used_today = 0 (calo 0,4 ≤ 1: non è un reset) |
| B-4 | S, x₀ = 40,0, x = 3,5 | used_today = 3,5 (reset) |
| B-5 | S, x₀ = 90, x = 103 | B = 1,11, used_today = 13, allarme (13 > 1,67) |
| B-6 | S di sabato | B = nullo |
| B-7 | S, nessuna base | B = nullo |
| B-8 | B = 4,78 | allarme sopra 7,17: usato 7,2 → sì; 7,17 → no |
| B-9 | S, venerdì 10-30 17:00, x₀ = 58, x = 60 | B = 42 (U = 1), used_today = 2 |
| B-10 | mobile `[mer 10-14 23:00, mer 10-21 23:00)`, pianificazione disattivata, ora mer 10-21 10:00 (ultimo giorno, parziale), x₀ = 80, x = 100,5 | U = 23/24, u(oggi) = 23/24, B = 20 (non 20,87), used_today = 20,5, grafico oltre |
| B-11 | stessa finestra, ora mer 10-14 23:30 (primo giorno, 1 h dentro), x₀ = 0, x = 2 | U = 7, u(oggi) = 1/24, B = 0,60, used_today = 2, avviso (2 > 0,89) |
| B-12 | giorni mobili `[mer 10-14 22:00, mer 10-21 22:00)`, orario disattivato, lettura alle 21:00 con x = 9 (x₀ = 6), ora mer 10-14 23:00, x = 1 | giorno di reset: x₀ = 0, B = 100 / 7 × 2/24 = 1,19 (non 1,12), used_today = 1 |
| B-13 | come B-12 con x = 5 / x = 8 | used_today = 5 / 8 (non 0 / 2) |
| B-14 | giorni mobili `[mer 10-14 01:00, mer 10-21 01:00)`, lettura alle 00:05 con x = 97 (x₀ = 97), ora 10:00, x = 1 | giorno di reset: B = 100 / 7 × 23/24 = 13,69 (non 0,41), nessun avviso |
| B-15 | giorni mobili `[mer 10-14 22:00, mer 10-21 22:00)`, mar 10-20: x₀ = 97, 10:00 x = 97, 12:00 x = 1, ora 13:00 x = 6, stesso periodo (il provider ha restituito la quota in anticipo) | giorno di reset: U = 1 + 22/24, B = 52,17 (non 1,57), used_today = 6 |
| B-16 | come B-15 con 40,0 poi 39,6 | non è un giorno di reset: x₀ = 40, B = 31,30, used_today = 0 |
| B-17 | OF-13: offerta 2x in vigore, B = 48/15 = 3,20, used_today = 5 | allarme di ritmo (5 > 1,5 × 3,20 = 4,80); senza offerta B = 48/9 = 5,33, nessun allarme |

### 3.8 Quota ridistribuita

**D-3.18 Quota ridistribuita** `q = rem / U` (pp/unit): ciò che resta **adesso** sulle unità lavorative da oggi in poi (oggi per intero). Con le offerte: `q = rem / U'` sulle unità ponderate (§3.19, D-3.39), mentre la `U` inviata accanto resta quella **reale** — un numero di unità lavorative che l'app disegna come tale, non una grandezza ponderata. Accanto la quota equa `s = 100 / N'` (D-3.4). Segue il consumo di oggi mentre il giorno scorre (B no). Nulla con `U = 0` o `N = 0`. È il segnale di pacing primario: non richiede storico.
**D-3.19 Rapporto** `ρ = q / s`.

| # | Input | Atteso |
|---|---|---|
| Q-1 | S, x = 60 | q = 4,444, s = 4,545, U = 9, ρ = 0,978 |
| Q-2 | S, x = 40 | q = 6,667, ρ = 1,467 |
| Q-3 | S, x = 80 | q = 2,222, ρ = 0,489 |
| Q-4 | S di sabato 10-24, x = 70 | U = 5, q = 6,0, ρ = 1,32 |
| Q-5 | S, x = 100 | q = 0, ρ = 0 |
| Q-6 | inizio finestra, S il 10-01 09:00, x = 0 | U = 22, q = s = 4,545, ρ = 1 |

### 3.9 Prospettiva oraria (finestre a ore mobili)

**D-3.20** `hoursLeft = max(0, resetsAt − now)`; `projectedAtReset = x + v × hoursLeft` (nessun ritmo misurato vale 0); con le offerte `x + v ×` (integrale di `w` sulle ore rimaste) (§3.19); `autonomiaHours = 0` se `x ≥ 100`, `(100 − x) / v` se `v > 0` — con le offerte le ore reali fino a 100, camminando i pesi — altrimenti nullo. Nulla senza istante di reset. **Reset passato** (`resetsAt ≤ now`, dati vecchi, E5): `hoursLeft = 0`, `projectedAtReset = x`, `autonomyHours` nullo qualunque siano `x` e `v`, e la finestra non ha verdetto prospettico (il passo 2 del §3.10 non si applica). Con le offerte anche `x* = 100 ×` ore ponderate trascorse `/` ore ponderate della finestra, `s_h = 100 /` ore ponderate della finestra, `C = rem /` ore ponderate rimaste (§3.19).

| # | Input | Atteso |
|---|---|---|
| H-1 | x = 67, 2 h al reset, v = 10 | proiettato 87, autonomia 3,3 h |
| H-2 | x = 67, 2 h al reset, v = 20 | proiettato 107, autonomia 1,65 h |
| H-3 | x = 67, 2 h al reset, v = nullo | proiettato 67, autonomia nulla |
| H-4 | x = 100, 2 h al reset | proiettato ≥ 100, autonomia 0 |
| H-5 | reset passato: resetsAt 09:00, ora 10:00, x = 80, v = 10 | hoursLeft 0, proiettato 80, autonomia nulla, verdetto nessun pacing |

### 3.10 Verdetto

Valutato in quest'ordine; vince il primo che si applica. `p` è il ritmo misto, `preliminary` è `E < 2`.

1. `x ≥ 100` → **esaurita**.
2. Ore mobili con il reset ancora davanti (`resetsAt > now`): `projectedAtReset > 100` → **a rischio** (con ore di autonomia), altrimenti **in linea**. Con il reset passato si scende al passo 5 (E5).
3. Con una ridistribuzione (`q`, `s > 0`):
   a. `p` noto, non preliminare, e `p > 1,5 × q` → **a rischio** (ritmo).
   b. `ρ < 0,5` → **a rischio**; `ρ < 0,95` → **indietro**; `ρ ≤ 1,05` → **in linea**; altrimenti **avanti**.
4. Nessuna ridistribuzione ma un ritmo: `a < R` → **a rischio** (autonomia); `proj > 100` → **a rischio** (proiezione); altrimenti **in linea**.
5. Niente di noto → **nessun pacing**.

Il widget si apre prima su una finestra esaurita o a rischio, poi sulla più usata, poi su quella con pacing.

| # | Input | Atteso |
|---|---|---|
| V-1 | S, x = 100 | esaurita |
| V-2 | S, x = 60 (ρ 0,978), p = 4,743 | in linea |
| V-3 | S, x = 65 (ρ 0,856), p = 4,86 | indietro |
| V-4 | S, x = 80 (ρ 0,489) | a rischio |
| V-5 | S, x = 40 (ρ 1,467) | avanti |
| V-6 | S, x = 60 (ρ 0,978), p = 7,0 (> 1,5 × 4,444 = 6,667) | a rischio (ritmo) |
| V-7 | come V-6 ma preliminare | in linea |
| V-8 | ρ esattamente 0,95 / 1,05 / 0,5 | in linea / in linea / indietro |
| V-9 | ore mobili, proiettato 87 / 107 | in linea / a rischio (1,65 h) |
| V-10 | nessuna ridistribuzione, a = 8,4 < R = 8,625 | a rischio (autonomia) |
| V-11 | periodo ignoto, nulla calcolabile | nessun pacing |
| V-12 | scelta: 5 ore al 67 % in linea, settimanale al 55 % a rischio | prima la settimanale |

### 3.11 Valutazione (costanza)

**D-3.21 Delta giornaliero** di un giorno completato: `x_fine − x₀` di quel giorno (pp), nullo in un giorno di reset (D-3.35) o se negativo (reset nel mezzo, non attribuibile); la base del giorno se registrata, altrimenti l'ultimo valore del giorno prima. **Quota ideale del giorno** `s × u(giorno)` (con le offerte `s × u'(giorno)`, §3.19).
**D-3.22 Valutazione (costanza)**: sugli ultimi 7 o 30 giorni completati con quota ideale > 0 e un delta: per giorno lo scarto dalla quota `e = min(1, |delta − quota| / quota)` (un giorno senza uso e un giorno al doppio della quota valgono entrambi 1: la valutazione è **simmetrica**, non premia più il risparmio, HYP#67), `avg = media(e)`, stelle `5` se `avg ≤ 0,10`, `4` se `≤ 0,25`, `3` se `≤ 0,50`, `2` se `≤ 0,75`, altrimenti `1`. I giorni liberi sono esclusi. Con le offerte la quota di un giorno è `s × u'(giorno)`, anche per un giorno valutato che precede il periodo (un'offerta finita con quello prima, §3.19). **Nessuna valutazione** (nulla) senza giorni utilizzabili, **senza alcun consumo** nei giorni valutati, o se la finestra è a ore mobili o senza pacing. Oggi non si valuta mai.

| # | Input | Atteso |
|---|---|---|
| R-1 | quota 4,55; delta 2,0, 4,55, 9,1 | scarti 0,56, 0, 1; media 0,52 → **2 stelle** (4 prima di HYP#67, che premiava il risparmio) |
| R-2 | delta 0, 0 | nessuna valutazione (niente consumato) |
| R-3 | delta 0, 1,0 (quota 4,55) | scarti 1, 0,78 → media 0,89, 1 stella |
| R-4 | un giorno di reset (delta nullo) tra due giorni sulla quota | il giorno di reset è ignorato: media 0, 5 stelle |
| R-5 | media 0,10 / 0,25 / 0,50 / 0,75 / 0,76 | 5 / 4 / 3 / 2 / 1 stelle |
| R-6 | un sabato con uso 3,0 | escluso (quota 0) |
| R-10 | quota 10; delta 9, 11, 10, 12, 8 | scarti 0,1, 0,1, 0, 0,2, 0,2; media 0,12 → **4 stelle** |
| R-11 | quota 4,55; delta 0 e 13,65 (tre volte la quota) | entrambi gli scarti limitati a 1: lontano dall'ideale sotto quanto sopra |

### 3.12 Grafico, picco/media, serie

**D-3.23 Slot del grafico**: gli ultimi 7 o 30 giorni che terminano oggi e 2 o 5 giorni a venire. Per slot: `delta` (passato e oggi), `fullShare = s` (solo dentro il periodo), `dayUnit` e il **budget mobile**. `dayUnit` è sempre l'unità **reale** del giorno, una frazione di giorno lavorativo (1 / 0,5 / 0) che l'app disegna come tale; con le offerte `fullShare = s ×` peso medio della parte del giorno dentro la finestra, quindi `fullShare × dayUnit = s × u'(giorno)` e l'app non deve cambiare (§3.19, D-3.39):
- giorno passato con una base `x₀(d)`: `(100 − x₀(d)) / W(d, end) × u(d)`, con `x₀(d) = 0` in un giorno di reset (D-3.35);
- oggi: `B`;
- giorno futuro: `q × u(d)`;
- fuori dal periodo o senza pacing: nessuno.
Con le offerte i budget usano le unità ponderate di quel giorno (`W'(d, end)` al denominatore, `u'(d) = u(d) ×` peso medio del giorno) e quelli futuri `q × u'(d)` (§3.19, D-3.39); le barre e i delta restano punti percentuale come consumati.
`overBudget = delta > limite` dove `limite` è il budget mobile, o `s × u(d)` se non c'è; disuguaglianza stretta.
In una finestra a giorni mobili (#329) un giorno è dentro il periodo quando si sovrappone a `[start, end)`, quindi conta anche l'ultimo giorno, parziale, e `u(d)` è solo la sua parte dentro la finestra, `Wᵣ(max(start, d), min(end, d + 1))` (D-2.2); il budget di un giorno passato divide per `Wᵣ(max(start, d), end)`. I cicli di fatturazione restano a giorni locali interi.
**D-3.24 Picco / media**: sui giorni completati (prima di oggi) con un delta, giorni liberi inclusi.
**D-3.25 Serie**: contando all'indietro dal giorno completato più recente; un giorno libero senza uso si salta; un giorno `overBudget`, o senza alcun limite, la interrompe. Nulla senza un limite con cui confrontare o senza alcun consumo.

| # | Input | Atteso |
|---|---|---|
| C-1 | S, gio 10-15, x₀ = 52 | budget = 48 / 12 × 1 = 4,0 |
| C-2 | delta 4,2 / 4,0 contro 4,0 | oltre / non oltre |
| C-3 | S, x = 60, slot mer 10-21 | q × 1 = 4,44 |
| C-4 | S, slot sab 10-24 | 0 |
| C-5 | slot prima del 10-01 | nessun budget, nessuna quota, mai oltre |
| C-6 | giorni completati (dal più recente): lun 2,0 sotto, dom 0, sab 0, ven 3,5 sotto, gio 5,0 oltre | picco 5,0, media 2,1, serie 2 |
| C-7 | tutti i delta 0 | picco 0, media 0, serie nulla |
| C-8 | un solo giorno completato | picco/media nascosti (servono 2 giorni) |

Righe a giorni mobili (#329): finestra `[mer 10-14 23:00, mer 10-21 23:00)`, pianificazione disattivata, `N = 1/24 + 6 + 23/24 = 7`, `s = 14,29`.

| # | Input | Atteso |
|---|---|---|
| C-14 | ora mer 10-21, gio 10-15 con x₀ = 0 | budget = 100 / (6 + 23/24) × 1 = 14,37, non 100 / 6 = 16,67 |
| C-15 | ora mer 10-21 (ultimo giorno, parziale), B = 20, delta 30 | budget 20, oltre |
| C-16 | ora mer 10-21, mer 10-14 (primo giorno, 1 h dentro) con x₀ = 0, delta 2 | u = 1/24, budget = 100 / 7 × 1/24 = 0,60, oltre |
| C-17 | ora lun 10-19, q = 10 | mer 10-21 a venire: q × 23/24 = 9,58; gio 10-22: nessun budget, nessuna quota |
| C-18 | finestra di B-12, ora gio 10-15, mer 10-14 giorno di reset con x₀ = 6 chiuso a 8 | budget 1,19, lo stesso di quel giorno; delta nullo, mai sopra |

### 3.13 Riepilogo proiezione e «preliminare»

Proiezione e autonomia poggiano su `E` unità lavorative; sotto **2** sono segnate *preliminari* e il colore di avviso e la priorità del ritmo nel verdetto sono spenti.

| # | Input | Atteso |
|---|---|---|
| P-1 | S, x = 60, p_r = 5,0 | x/E = 4,486, p = 4,743, proj = **100,9**, a = **8,4**, giorni lavorativi al reset 8,6 |
| P-2 | S, x = 60, senza p_r | p = 4,486, proj = 98,7, a = 8,9 |
| P-3 | S il 10-01 09:00, x = 0 | E = 0, p nullo, proj = 0, a = ∞ (nascosta), preliminare |
| P-4 | S, x = 100 | a = 0 |
| P-5 | S, x = 0,05 | indice di efficienza nullo (< 0,1) |
| P-6 | S, x = 60 | indice di efficienza = 4,545 / 4,486 = **1,01**; ritmo percentuale π = 100 × 60 / 60,80 = **98,7** |
| P-7 | S, x = 103 | p = 7,70, proj = 169,4 (senza limite); vince il verdetto esaurita |

### 3.14 Consigli

Un consiglio è un **dato** (`{ key, params }`); i candidati sono quelli la cui condizione vale, se ne sceglie uno a caso tra loro, nessuno → nessun consiglio. **Una quota esaurita (`x ≥ 100`) non ha alcun candidato** (I-3, D3): le condizioni sotto valgono solo con `x < 100`. Un consiglio si mostra solo quando aggiunge un'azione o una causa che nessun altro numero dice.

| Chiave | Condizione | Parametri |
|---|---|---|
| `autonomy` | non preliminare, `x < 100`, `0 < a < R` (finita), e la riduzione mostrata è **tra 1 % e 99 %** | `a`, `R`, `reduction = (1 − a / R) × 100` |
| `unused` | non preliminare, `x < 100`, una proiezione (§3.5, non ore mobili) sotto **95** | `unused = 100 − proj` (HYP#67: sostituisce il consiglio `rating`, che lodava il risparmio accanto a una proiezione rossa) |
| `nearReset` / `nearResetToday` | giorni al reset ≤ 2 (< 1 → *oggi*, coerente con il testo «meno di un giorno»; il codice TypeScript usa i giorni di calendario = 0) e `x ≥ 70` | giorni, `x` |
| `cause` | la causa di consumo è chiara (§3.15) | percentuali, giorni |

| # | Input | Atteso |
|---|---|---|
| TP-1 | a = 8,4, R = 8,6 | `autonomy`, riduzione 2 % |
| TP-2 | a = 0 (x = 100) | nessun consiglio `autonomy` (§8, #73) |
| TP-3 | a = 0,04, R = 8,6 (riduzione 99,5 → 100) | nessun consiglio `autonomy` |
| TP-4 | a = 8,58, R = 8,6 (riduzione 0,23 → 0) | nessun consiglio `autonomy` |
| TP-5 | proj 94 | `unused`, 6 % |
| TP-10 | proj 95 | nessun consiglio `unused` |
| TP-11 | preliminare, proj 50 | nessun consiglio `unused` |
| TP-12 | proj 109,8, 5 stelle (il caso di HYP#67) | nessun consiglio `unused`, nessuna lode della valutazione |
| TP-6 | x = 72, 2 giorni / 0 giorni al reset | `nearReset` / `nearResetToday` |
| TP-7 | x = 69, 1 giorno al reset | nessun consiglio |
| TP-8 | preliminare | nessun consiglio `autonomy` |
| TP-9 | x = 100, 1 giorno al reset, 5 stelle, causa chiara | nessun consiglio (esaurita) |

### 3.15 Insight locali (Claude, opzionali)

**D-3.26 Resa**: sui giorni presenti sia nello storico della quota sia nelle sessioni locali, con delta positivo e token di output: `Σ token di output / Σ delta` (token per pp), con le offerte `Σ work(d)/f0` al posto di `Σ delta` (§3.19). Servono ≥ 3 giorni e ≥ 1 pp in totale. Tendenza: resa della seconda metà sulla prima, in %.
**D-3.27 Causa del consumo**: ≥ 5 giorni confrontati; giorni sopra la mediana dei delta contro gli altri (con le offerte: sopra la mediana del lavoro); dichiarata solo quando la quota di token prodotti sopra 150k di contesto è ≥ 1,5× e ≥ 20 punti più alta nei giorni pesanti.

| # | Input | Atteso |
|---|---|---|
| Y-1 | token/delta: 30k/3, 45k/3, 60k/3 | 15 000 token/pp; tendenza +100 % |
| Y-2 | solo 2 giorni | nulla |
| Y-3 | delta totale 0,8 pp | nulla |
| Y-4 | delta 1..5, quota di alto contesto 60 % (giorni 4-5) contro 20 % (giorni 1-3) | causa (60, 20, 5 giorni) |
| Y-5 | idem, 30 % contro 20 % | nulla (scarto 10 < 20) |
| Y-6 | 4 giorni | nulla |

### 3.16 Fine periodo e rinnovo

La fine del periodo è, in ordine: il `resetsAt` della finestra, il `subscriptionRenewsAt` del provider, il giorno del mese manuale (`resolveRenewalDate`: la prima occorrenza strettamente dopo `now`). È supportato solo `dayOfMonth`. Un giorno oltre la lunghezza del mese (29-31) vale l'ultimo giorno di quel mese, mai il mese seguente.

| # | Input | Atteso |
|---|---|---|
| N-1 | giorno 15, ora 10-20 | 2026-11-15 |
| N-2 | giorno 20, ora 10-20 10:00 | 2026-11-20 (il giorno è già iniziato, strettamente dopo) |
| N-3 | reset di finestra 10-27 e rinnovo del provider 11-01 | fine 10-27 |
| N-4 | nessun reset di finestra, rinnovo del provider 11-01 | fine 11-01 |
| N-5 | nessuno dei due, giorno manuale 15 | fine 2026-11-15 |
| N-6 | giorno 31, ora 10-20 | 2026-10-31 |
| N-7 | giorno 31, ora 10-31 | 2026-11-30 (mese più corto: il suo ultimo giorno) |
| N-8 | giorno 30, ora 01-31 | 2026-02-28 (l'occorrenza di gennaio è passata; febbraio è ridotto all'ultimo giorno) |
| N-9 | giorno 29, ora 2028-02-10 | 2028-02-29 (anno bisestile) |

### 3.17 Notifiche

Le notifiche basate sul ritmo (HYP#68, epica HYP#63) sostituiscono la notifica a soglia fissa (`x ≥ 80`): avvisano quando il ritmo porta oltre la quota prima del reset, e quando una buona parte resterebbe inutilizzata. Le soglie sono costanti fisse, non impostazioni.

**D-3.31 Eccesso**: `Π` è il previsionale di una finestra a giorni (D-3.9, con le offerte `x + p × R'` di D-3.39), **non preliminare** (§3.13), oppure il previsionale al reset di una finestra a ore mobili (D-3.20) con il reset ancora davanti. Definito quando `x < 100` e `Π ≥ 115`; il suo **scalino** è `k = ⌊(Π − 115) / 10⌋` (0 da 115, 1 da 125, 2 da 135…). Senza (sotto 115, esaurita, preliminare, nessun reset davanti) non c'è eccesso.
**D-3.32 Momento di esaurimento** di un eccesso: su una finestra a ore mobili `now + autonomyHours` (D-3.20); su una finestra a giorni il **giorno locale** in cui le unità lavorative da adesso, contate giorno per giorno (quel che resta di oggi, poi l'unità di ogni giorno, D-2.2), raggiungono per prime l'autonomia `a` (D-3.10). `Π > 100` dà `a < R`, quindi quel giorno viene prima del reset.
**D-3.33 Sottouso**: una finestra a giorni, non preliminare, con `E / N ≥ 0,75` (passati tre quarti delle unità lavorative **reali** del periodo, D-2.2) e `Π < 80` (`Π` di D-3.39 con le offerte): `unused = 100 − Π`, `left = 100 − x`. Mai su una finestra a ore mobili: senza filtro sull'orario di lavoro scatterebbe ogni poche ore, anche di notte.
**D-3.34 Quasi esaurita**: qualsiasi finestra con `98 ≤ x < 100`, ore mobili comprese, preliminare o no: l'ultimo avviso prima che la quota finisca, con il tempo di fermarsi a un buon punto. A 100 non direbbe niente di nuovo.

| # | Input | Atteso |
|---|---|---|
| OU-1 | a giorni, x = 60, Π = 114,99 | nessun eccesso |
| OU-2 | a giorni, x = 60, Π = 115 | scalino **0** |
| OU-3 | a giorni, x = 60, Π = 124,99 | scalino 0 |
| OU-4 | a giorni, x = 60, Π = 125 | scalino **1** |
| OU-5 | a giorni, x = 60, Π = 137 | scalino 2 |
| OU-6 | a giorni, x = 30, Π = 130, preliminare | nessun eccesso |
| OU-7 | a giorni, x = 100, Π = 140 | nessun eccesso (esaurita) |
| OU-8 | ore mobili, x = 60, v = 20 pp/h, 3 h al reset | projectedAtReset = 120, scalino 0, esaurita tra **2 h** |
| OU-9 | ore mobili, reset passato | nessun eccesso |
| OU-10 | OF-1: un'offerta 2x finisce prima del reset, proj 115,87 | l'eccesso compare per via dell'offerta: scalino 0 (senza proj 91,31) |
| RO-1 | lun–ven 1, sab–dom 0; martedì, resta 0,5 di oggi; a = 1,2 | si esaurisce **mercoledì** (0,5 + 1 = 1,5 ≥ 1,2) |
| RO-2 | come RO-1, a = 0,3 | si esaurisce **oggi** |
| RO-3 | lun–ven 1; venerdì, resta 0,4; a = 0,9 | si esaurisce **lunedì** (il fine settimana conta 0) |
| RO-4 | come RO-1, a = 0,5 | si esaurisce **oggi** (raggiungere `a` esattamente conta) |
| UU-1 | a giorni, E/N = 0,74, Π = 60 | nessun sottouso |
| UU-2 | a giorni, E/N = 0,75, x = 50, Π = 79 | sottouso: inutilizzato **21**, rimasto **50** |
| UU-3 | a giorni, E/N = 0,80, Π = 80 | nessun sottouso |
| UU-4 | a giorni, E/N = 0,90, Π = 60, preliminare | nessun sottouso |
| UU-5 | ore mobili, passato l'80 % della finestra, projectedAtReset 40 | nessun sottouso |
| UU-6 | OF-12: un'offerta 2x iniziata a metà finestra, proj 78,81 con E/N = 0,88 | sottouso: inutilizzato **21,19**, rimasto **27** (senza offerta proj 80,57, nessuno) |
| AO-1 | x = 97,99 | non quasi esaurita |
| AO-2 | x = 98 | quasi esaurita |
| AO-3 | ore mobili, x = 99,5 | quasi esaurita |
| AO-4 | x = 100 | non quasi esaurita (esaurita) |

**Livello** (Impostazioni, salvato dal core): **Off** (nessuna), **Solo eccesso** (eccesso, quasi esaurita e ritmo di oggi), **Tutte** (predefinito: anche il sottouso). Uno store senza livello, come lo lasciava la soglia, si legge **Tutte**.

| Notifica | Condizione | Frequenza |
|---|---|---|
| Eccesso | una finestra ha un eccesso (D-3.31): "al ritmo attuale {account} · {finestra} si esaurisce {momento}, prima del reset {reset}" | uno scalino più alto dell'ultimo notificato per la stessa finestra e periodo; su una finestra a giorni al massimo una volta al giorno, su una a ore mobili ogni scalino; sotto 115 la finestra riparte da capo |
| Sottouso | una finestra ha un sottouso (D-3.33), livello Tutte: "{account} · {finestra}: ancora {left}% disponibile, a questo ritmo circa il {unused}% resterà inutilizzato" | una volta per finestra e periodo |
| Quasi esaurita | una finestra è quasi esaurita (D-3.34), livello Solo eccesso o Tutte: "{account} · {finestra} è al {used}%: la quota è quasi finita. Fermati a un buon punto e, se serve, fatti preparare un prompt per continuare la sessione in un altro modo." | una volta per finestra e periodo |
| Ritmo di oggi | una finestra con pacing ha `used_today > 1,5 × B`, `B > 0` (D-3.17) | una volta al giorno per account |

| # | Sequenza (una finestra, un periodo) | Notificato |
|---|---|---|
| NF-1 | giorno 1: scalino 0 | scalino 0 |
| NF-2 | giorno 1: scalino 0, più tardi di nuovo scalino 0 | scalino 0 una volta |
| NF-3 | giorno 1: scalino 0, più tardi scalino 1 | solo scalino 0 (una volta al giorno); giorno 2 scalino 1: sì |
| NF-4 | giorno 1: notificato scalino 1; giorno 2: sotto 115; giorno 3: scalino 0 | giorno 1 scalino 1, giorno 3 scalino 0 (riparte) |
| NF-5 | ore mobili: scalino 0 alle 10:00, scalino 1 alle 10:30, scalino 1 alle 11:00 | 10:00, 10:30 |
| NF-6 | ore mobili: notificato scalino 0, poi una nuova finestra (altro reset), scalino 0 | entrambi |
| NF-7 | sottouso il giorno 22, di nuovo il giorno 23 | solo il giorno 22 |
| NF-8 | livello Solo eccesso: sottouso | nessuna |
| NF-9 | livello Off: eccesso, sottouso, ritmo di oggi | nessuna |
| NF-10 | quasi esaurita a 98, di nuovo a 99 | solo a 98 |
| NF-11 | quasi esaurita, poi un nuovo periodo (altro reset), quasi esaurita | entrambe |

### 3.18 Colori

**Scala del ritmo** (HYP#65, epic HYP#63): il valore principale e la proiezione sono colorati in base alla distanza dall'ideale, `d = valore − ideale` (pp), nelle due direzioni: bianco (il colore neutro del testo) a `d = 0`, poi gradualmente arancione e rosso sopra l'ideale, rosso pieno a `d ≥ 5`; blu e viola sotto, viola pieno a `d ≤ −5` (per esempio `d = 2.5` è a metà strada verso il rosso, `d = −2.5` a metà verso il viola, `d = 7` rosso pieno). L'ideale è `x*` (D-3.29) per il valore principale, 100 per la proiezione (D-3.9; nessun colore se preliminare) e per la proiezione al reset di una finestra a ore mobili (D-3.20). Senza ideale il valore non è colorato. Una tacca discreta sulla barra principale mostra `x*`, con il valore nel tooltip. Il colore non è mai l'unico segnale: valori e testi restano.

Usato/budget di oggi: arancione dall'80 % del budget (costante fissa da HYP#68, non più la soglia di notifica), rosso oltre il 100 % di esso. Barra del grafico: rossa se `overBudget`. Tutto dalle stesse quantità di sopra, mai da copie arrotondate a parte.

### 3.19 Offerte di quota: linea del tempo, pesi e lavoro (#358, #546)

Un'**offerta** moltiplica la quota: con fattore 2 lo stesso lavoro sposta la percentuale a metà velocità. `f(t)` è il fattore in vigore per la finestra all'istante `t` (`usage.FactorAt`: un'offerta del provider vince su una manuale sulla stessa finestra, poi la più grande in vigore; 1 se nessuna), `f0 = f(now)`. L'**offerta che lo snapshot riporta per una finestra** (`pacing.windows[].offer`, #548) è quella in vigore ora, scelta una volta sola da `usage.OfferAt`: un'offerta del provider vince su una manuale sulla stessa finestra, poi il fattore più grande, a parità quella che finisce più tardi (senza fine, ultima di tutte); `null` se nessuna — il widget mostra il suo contrassegno.

**D-3.36 Linea del tempo e peso.** La linea del tempo `f(t)` è una funzione a gradini: prima del primo cambiamento registrato `f = 1`. Il **passato** (`t ≤ now`) è la funzione a gradini registrata nello storico della finestra (`history.State.factorChanges`, D-3.40); il **futuro** (`t > now`) è sempre ricalcolato dalle offerte in mano (provider + manuali) al momento dello snapshot — anche a una lettura non fresca — mai dalle voci registrate. `f0 = f(now)` viene dalle offerte in mano, e la linea del tempo **lo mantiene da adesso in poi**: quando il passato registrato dice a `now` un altro fattore (una lettura non fresca, o un'offerta manuale aggiunta tra due letture), si aggiunge una voce `{now, f0}`, così gli istanti dopo `now` pesano `f0 / f0 = 1` (OF-15). Il **peso** di un istante è `w(t) = f0 / f(t)`: un'unità di lavoro costante a `t` sposta la percentuale `w(t)` volte quanto la sposta adesso. Senza offerte, o con un solo fattore su tutta la finestra, `w = 1` ovunque e ogni grandezza sotto è bit-identica a quella non ponderata (I-13, I-14): il codice prende il percorso semplice (il peso è nullo quando `f` è `f0` su tutto l'intervallo della finestra — un cambiamento all'inizio o alla fine dell'intervallo, o a `f0` stesso, non conta), gli stessi numeri.

**D-3.37 Unità ponderate.** `N'`, `E'`, `R'`, `U'`, `u'(giorno)` sono `N`, `E`, `R`, `U`, `u(giorno)` con ogni parte di un giorno moltiplicata per il peso medio sulla parte di calendario del giorno che rappresenta, tagliata alla finestra: un giorno intero, la sua media sul giorno; per oggi `e'` usa la media su [inizio del giorno, now] e **il resto di oggi** la parte di `R'` usa la media su [now, fine della parte di oggi dentro la finestra] — `R' = (u(oggi) − e) ×` quella media `+ i giorni ponderati dopo`, e `N' = E' + R'` (I-15); `U'` e `u'(oggi)` usano la media sull'intero oggi (quindi il budget di oggi resta fisso quando un'offerta nota finisce durante il giorno, OF-3). Le lunghezze dei giorni sono quelle reali (23/25 h nei giorni in cui cambia l'ora legale). `H' = R' × hoursPerDay`. Ore mobili: lo stesso integrale sulle ore. Le **reali** `N`, `E`, `R`, `U` restano quel che sono: ciò che si mostra come unità lavorative, ciò che decide il preliminare (`E < 2`) e i tre quarti del sottouso (D-3.33). Invarianti: `E' + R' = N'` e `0 ≤ R' ≤ N'` (I-15).

**D-3.38 Lavoro nel periodo.** `work(d)` è `DailyPoint.Work`, o il delta del giorno se assente (#545). `X' = x + Σ` sui punti giornalieri del periodo di `(work(d)/f0 − rawDelta(d))` `+ P × (f(inizio periodo)/f0 − 1)`, dove `rawDelta(d) = used − base` del punto (in un giorno di reset, quel che il punto dice dal reset), `P = max(0, x − Σ rawDelta)` è la parte di `x` che nessun punto giornaliero copre (un'installazione fresca a metà finestra) e `f(inizio periodo)` è il fattore della linea all'inizio del periodo. I punti sono percorsi **per giorno**, e entrambe le somme ripartono da un punto la cui base è 0 — un reset dentro la finestra (D-3.35, B-15: il provider restituisce la quota in anticipo, stesso periodo) o il primo giorno di una finestra a giorni mobili: i punti prima appartengono alla vecchia finestra e `x` contiene solo ciò che è stato consumato dal reset (OF-16). Mai sotto 0. Senza offerte ogni termine è 0 e `X' = x`.

**D-3.39 Formule con le unità ponderate** (al posto delle reali dove §3 lo dice):
- `s = 100/N'`; `x* = 100 E'/N'`; `π = 100 x/x*`; `idx` di conseguenza; `s_h` da `s` (D-3.4, D-3.5, D-3.29, D-3.30).
- `p_r = Σ work(d)/f0 / Σ u(d)` sugli stessi giorni di D-3.7, con unità reali. Miscela: `p = (X'/E + p_r)/2` con il vero `E` (D-3.8).
- `proj = x + p × R'` (D-3.9). `a` = le unità lavorative **reali** fino a che `x` non arriva a 100 al ritmo `p`, camminando i pesi in avanti da adesso **solo dentro la finestra** — per un ciclo di fatturazione il giorno del reset non conta, W tronca a mezzanotte come RunOutDay — e oltre il reset in forma chiusa `a =` unità reali finora `+ (target − ponderate finora) /` ultimo peso, con l'ultimo peso appena **prima** del reset (`f0 / f(reset⁻)`, non `f(reset)`): finito anche quando il calendario non ha più giorni lavorativi, e un'offerta che finisce esattamente al reset equivale a nessuna offerta (I-14, OF-17) (D-3.10); allora `a < R` mantiene il suo significato, e il giorno di esaurimento, il verdetto e il consiglio continuano a usare `a` e `R` come sono (D-3.32, §3.10, §3.14).
- `B = (100 − x₀)/U' × u'(oggi)` (D-3.15); `q = rem/U'` (D-3.18); `C = rem/H'` (D-3.12); `T = min(C, s_h)` (D-3.13).
- grafico: `dayUnit` resta la vera `u(d)`; `fullShare = s ×` peso medio della parte del giorno dentro la finestra, quindi `fullShare × dayUnit = s × u'(d)`; il budget di un giorno passato usa `W'(d, end)` e `u'(d)`, i budget futuri `q × u'(d)`; quota di valutazione `s × u'(d)` (D-3.22, D-3.23). La `U` inviata nella ridistribuzione resta quella reale. Barre e delta restano punti percentuale come consumati; serie e oltre-budget seguono dagli stessi budget.
- resa e causa del consumo (§3.15) confrontano i giorni tra loro: `work(d)/f0` al posto del delta.
- ritmo istantaneo `v`: ogni incremento tra due campioni conta `× fattore del campione più recente / f0` (D-3.11); la tendenza usa lo stesso `f0` per entrambi i ritmi (D-3.28); il rilevamento dei reset resta sui valori grezzi.
- ore mobili: `projectedAtReset = x + v × (integrale di w sulle ore rimaste)`; `autonomyHours` = ore reali fino a 100, camminando i pesi dentro la finestra e oltre il reset all'ultimo peso appena prima di esso, in forma chiusa (mai +Inf, OF-17); `x* = 100 ×` ore ponderate trascorse `/` ore ponderate della finestra; `s_h = 100 /` ore ponderate della finestra; `C = rem /` ore ponderate rimaste (D-3.20).
- usato oggi, rimanente, quasi esaurita: invariati (D-3.2, D-3.16, D-3.34).

**D-3.40 La linea del fattore registrata** (`history.State.factorChanges`, `{at, factor}`, omessa se vuota, quindi uno store senza offerte resta byte-identico). `history.Record` la scrive a ogni lettura fresca: si tengono le voci a o prima della lettura, se ne aggiunge una alla lettura se il fattore differisce dal valore che la linea ha lì — **sostituendo solo una voce allo stesso istante**, così una fine non annunciata di un'offerta non cancella il suo inizio (OF-14) — poi i cambiamenti **futuri** noti adesso dalle offerte (così un'offerta la cui fine era nota finisce al suo momento esatto anche se l'app era chiusa allora, OF-9). Una voce iniziale con fattore 1 è eliminata: dice quel che "prima della prima voce" dice già, quindi una finestra le cui offerte sono tutte più vecchie della ritenzione torna a non avere alcun campo (OF-14). Se la finestra non ha ancora punti giornalieri, la prima voce è datata all'inizio del periodo quando è noto (OF-8). Potata per la ritenzione giornaliera, tenendo sempre l'ultima voce prima del taglio.

Casi limite con le offerte (scenario S salvo diversa indicazione; "senza offerta" è lo stesso input senza l'offerta):

| # | Input | Atteso |
|---|---|---|
| OF-1 | offerta 2x dall'inizio del periodo fino a **ven 2026-10-23 00:00** (prima del reset); ora mar 10-20 10:00, e = 0,375; 13 giorni lavorativi passati con delta 4 pp ciascuno (work 8), x₀ = 52, x = 56 | N' = 28, E' = 13,375, R' = 14,625, U' = 15, H' = 117; s = 25/7 = 3,571, x* = 47,77; X' = 56, p_r = 4, p = 438/107 = 4,093; **proj = 115,87** (eccesso scalino 0, si esaurisce ven 10-29), senza offerta 91,31; a = 6,69 < R = 8,625 (senza offerta 10,75); B = 48/15 = 3,20 (senza offerta 5,33); q = 44/15 = 2,933, ρ = 0,821 → indietro; C = 44/117 = 0,376, T = 0,376; v = 3 (campioni 09:00 53, 10:00 56 a fattore 2) |
| OF-2 | offerta 2x da **gio 2026-10-15 00:00**, senza fine; ora 10-20 10:00; i 10 giorni lavorativi prima del 10-15 con delta 6 pp (fattore 1, niente work), i giorni 10-15/16/19 con delta 3 pp (work 6); x₀ = 69, x = 72 | N' = 32, E' = 23,375, R' = U' − e' = 8,625, U' = 9; s = 3,125, x* = 73,05; X' = 72 − 56/2 = 44, p_r = 3, p = 3,065; proj = 72 + p × 8,625 = **98,44** (nessun eccesso), senza offerta 108,15 (sotto 115 anche quella); B = 31/9 = 3,44 (come senza offerta, qui U' = U); q = 28/9, ρ = 0,996 → in linea; a = 11,16 > R, nessun esaurimento |
| OF-3 | offerta 2x fino a **oggi 10-20 14:00**; x₀ = 60 | alle 10:00 (f0 = 2, e = 0,375): u'(oggi) = (14×1 + 10×2)/24 = 17/12, U' = 209/12, E' = 107/8, R' = (1 − 0,375) × media([10:00, 24:00)) + 16 = 239/14 (media = (4×1 + 10×2)/14 = 12/7), N' = E' + R' = 1705/56, B = 40 × 17/209 = 3,25; alle 15:00 (f0 = 1, e = 1): u'(oggi) = 17/24, U' = 209/24, E' = 13/2 + 8/15 = 211/30, R' = 8, N' = 451/30, **B = la stessa 3,25** — il budget non si muove quando l'offerta finisce durante il giorno; `dayUnit` del grafico resta 1 e `fullShare = s × u'(oggi)` |
| OF-4 | 7 giorni mobili [mer 10-14 23:00, mer 10-21 23:00), orario disattivato, offerta 2x fino a **ven 10-16 00:00** (prima del reset), ora sab 10-17 18:38; punti: 10-14 delta 0 (u = 1/24), 10-15 delta 6 work 12, 10-16 delta 4 (niente work), oggi delta 20; x₀ = 10, x = 30 | N' = 155,5/24 = 6,479 (N = 7), E' = 3308/1440 = 2,297 (E = 2,818), R' = 6022/1440 = 4,182 = R, U' = 119/24, e' = 1118/1440; s = 4800/311 = 15,43, x* = 35,46; X' = 30 + 6 = 36, p_r = 384/49 = 7,84, p = 10,31; proj = 30 + p × 4,182 = **73,10**, senza offerta 62,50; B = 90 × 24/119 = 18,15 (come senza offerta) |
| OF-5 | 5 ore mobili [10-20 08:00, 13:00), offerta 2x fino alle **11:00** (dentro la finestra), ora 10:00, campioni 09:00 40, 10:00 42 | ore ponderate della finestra = 3×1 + 2×2 = 7, trascorse = 2, rimaste = 5; x* = 200/7 = 28,57, s_h = 100/7 = 14,29; v = (42−40)×2/2 = 2; projectedAtReset = 42 + 2×5 = 52 (senza offerta 48); autonomyHours = 15 h camminando i pesi (senza offerta 29 h); C = 58/5 = 11,6, T = 11,6; in linea |
| OF-6 | due finestre: `monthly` con l'offerta di OF-1, `weekly` [mer 10-14 23:00, mer 10-21 23:00) senza | ogni finestra legge il suo fattore: `monthly` come OF-1 (N' = 28 …), `weekly` identica a una costruzione senza offerte (N = 7, E = 4058/1440 …) |
| OF-7 | offerta 2x su **tutta** la finestra [2026-09-30, 2026-11-02); work dello storico = 2 × delta | w = 1 ovunque: N' = N, E' = E, R' = R, U' = U, X' = x, p_r, proj, B, q, C, T e il verdetto **tutti uguali** alla costruzione senza offerta con le stesse percentuali (I-14) |
| OF-8 | prima lettura 10-20 10:00 fattore 2, nessun punto giornaliero ancora, inizio periodo 10-01, l'offerta finisce il 10-23 | `factorChanges` = [{10-01, 2}, {10-23, 1}]: la prima voce datata all'inizio del periodo; una lettura successiva il 10-23 a fattore 1 non aggiunge nulla (la linea ha già 1 lì) |
| OF-9 | app chiusa quando l'offerta è finita: voci {inizio, 2}, {10-23 14:00, 1} registrate prima delle 14:00; lettura successiva 10-23 18:00 a fattore 1 | la fine resta al suo momento esatto **14:00** (nessuna voce alle 18:00); lo snapshot alle 18:00 legge f(12:00) = 2, f(15:00) = 1 |
| OF-10 | lettura non fresca (`fresh` falso) con le offerte dell'ultima buona lettura che finiscono il 10-23 | il futuro è ricalcolato dalle offerte in mano anche a lettura non fresca: R' conta w = 2 dal 10-23; il passato viene solo dalle voci registrate |
| OF-11 | OF-1 | l'eccesso **compare** per via dell'offerta: scalino 0 a proj 115,87; senza proj 91,31, nessuno (OU-10) |
| OF-12 | ora mer 2026-10-28 10:00 (E = 19,375, E/N = 0,88), offerta 2x dal 10-20 00:00 ancora in vigore; i 13 punti prima del 10-20 sommano 52 a fattore 1, quelli dal 10-20 sommano 12 a fattore 2; x₀ = 64, x = 73, p_r = 2 | X' = 73 − 26 = 47, p = 2,213, proj = **78,81** → sottouso (inutilizzato 21,19, rimasto 27); senza offerta proj = 80,57, nessuno (UU-6) |
| OF-13 | come OF-1 ma x = 57 (used_today = 5) | B = 48/15 = 3,20 con l'offerta → allarme di ritmo (5 > 4,80); senza B = 48/9 = 5,33, nessun allarme (B-17) |
| OF-14 | letture 10-06 f2, 10-15 f1 (l'offerta è finita senza annonce), 10-18 f3, 10-22 f1, punti giornalieri dal 10-05 | `factorChanges` tiene tutte e quattro: [{10-06,2},{10-15,1},{10-18,3},{10-22,1}] — una voce è sostituita solo allo stesso istante; se ogni voce tenuta è più vecchia della ritenzione e la prima ha fattore 1, il campo torna assente |
| OF-15 | lettura non fresca con un'offerta **manuale** 2x fino al 10-23, niente registrato; ora 10-20 10:00, e = 0,375 | la linea del tempo mantiene {now, 2}: le ore dopo now pesano 1, non 2. Fatturazione (13 giorni passati delta 4, x₀ = 52, x = 56): E' = 26,75, R' = 14,625, N' = 331/8, q = 528/185, B = 816/185, X' = 28, p = 219/107, proj = 73559/856 = 85,93. Ore mobili [08:00, 13:00) con l'offerta manuale fino alle 11:00, campioni 09:00 40 / 10:00 42 a fattore 1: v = 1, ore ponderate rimaste = 5, projectedAtReset = 47, x* = 400/9, autonomyHours = 29,5 |
| OF-16 | B-15: il provider restituisce la quota in anticipo dentro lo stesso periodo — giorno di reset 10-12 (base 0), offerta 2x dal 10-12; ora 10-20 10:00, x₀ = 20, x = 23; i punti possono arrivare in qualsiasi ordine | X' riparte dal punto di reset: X' = 23 (i punti della vecchia finestra sono scartati), p = 505/214, proj = 74221/1712 = 43,35; su una finestra a giorni mobili con l'offerta finita prima di now (f0 = 1 ≠ 2 dell'offerta): X' = 34, proj = 103,40. Installazione fresca: solo il punto di oggi, linea registrata {10-01, 2}, {10-15, 1}, f0 = 1, x₀ = 52, x = 56: P = 52, X' = 56 + 52 × (2/1 − 1) = 108, p = 864/107, proj = 13444/107 = 125,64 → eccesso scalino 1 (senza il termine 75,35, nessuno) |
| OF-17 | un'offerta che copre tutta la finestra e **finisce esattamente al reset** | ogni campo è uguale alla build senza offerta su tutti e tre i tipi di finestra (I-14) — il cambiamento al reset non conta come dentro la finestra. Un calendario con tutti i giorni liberi e uso in un giorno libero: l'autonomia oltre il reset è la forma chiusa, finita, e il JSON la codifica. Un reset di fatturazione alle 15:00 (finestra costruita direttamente): il giorno del reset non conta, come a mezzanotte |

Proprietà (I-16): con lavoro costante per unità lavorativa, la proiezione da qualsiasi momento del periodo è uguale alla percentuale finale reale della finestra (piccola tolleranza) — con un calendario casuale e un'offerta casuale sui limiti dei giorni, registrando solo le letture fino a now; e con il calendario disattivato (lavoro uniforme nel tempo), offerte a qualsiasi minuto e now a qualsiasi minuto, su un ciclo di fatturazione e su una finestra di 7 giorni mobili con due offerte nel periodo: esatta.

---

## 4. Cadenza dell'aggiornamento (contesto per lo stato)

Un aggiornamento legge il provider, registra, calcola, tiene il risultato in memoria per il renderer. Dopo una lettura fresca in cui una finestra è salita, la successiva arriva dopo 5 minuti, altrimenti dopo l'intervallo configurato; i fallimenti rallentano per account. Solo i valori **appena letti** sono campioni. Vedi CLAUDE.md, *Auto-refresh*.

---

## 5. Casi limite

Ogni riga dice quanto valgono le quantità. «—» = indefinito, l'indicatore è nascosto (mai mostrato come 0). Scenario S salvo indicazione.

| # | Caso limite | Input | Atteso |
|---|---|---|---|
| E1 | **Inizio finestra** | S giovedì 10-01 09:00, x = 0, x₀ = 0 | E = 0, R = 22, idx —, proj 0, a nascosta, B = 4,55 (usato 0), q = s = 4,55, verdetto in linea, preliminare, T = 0,57, v — |
| E2 | **Ultimi minuti prima del reset** | S, ven 10-30 17:00, 7,9 h lavorate, x = 60, x₀ = 58 | R = 0,0125, proj 60,0, a = 14,7 > R (nessun consiglio), q = 40 (ρ 8,8, avanti), B = 42, **T = 0,57** (tetto 400 ignorato) |
| E3 | **Quota esaurita** | S, x = 100, x₀ = 90 | verdetto esaurita, a = 0, rem 0, q = 0, T = 0, B = 1,11 usato 10 (allarme di ritmo), nessun consiglio `autonomy`, nessuna spinta a consumare |
| E3b | **Oltre il limite** | S, x = 103 | come E3; valore mostrato 103, mai limitato; rimanente 0 |
| E4 | **Ancora nessun uso oggi** | S, x = x₀ = 60, nessuna attività | e = 0, E = 13, R = 9, used_today 0, B = 4,44, v = 0 o —, posizione misuratore 0, oggi non valutato |
| E5 | **Reset passato** (risposta vecchia, `resetsAt` < `now`) | finestra 5 ore, resetsAt 09:00, ora 10:00, x = 80 vecchio | nessuna quantità prospettica: hoursLeft 0, proiettato = 80, autonomia —, T —, verdetto solo da x (esaurita se ≥ 100, altrimenti nessun pacing); mostrato come non aggiornato fino alla prossima lettura fresca |
| E6 | **Data di reset mancante** | finestra mobile senza `resetsAt` | nessun pacing, nessun target, solo x |
| E6b | ciclo di fatturazione senza reset di finestra | rinnovo del provider 11-01 se c'è; altrimenti giorno manuale | vedi N-3..N-5 |
| E7 | **Orario disattivato** | S, disattivato | vedi T-10; idx = 1,04 per x = 60; T da H = 92,67 h: C = 0,43, s_h = 100/(31×8) = 0,40, T = 0,40 |
| E8 | **Giorno non lavorativo** | S, sab 10-24 10:00, x = x₀ = 70 | e = 0, B —, q = 6,0 (U = 5), limite dello slot 0, nessuna voce di valutazione (quota 0), la serie salta il giorno solo se non usato; con uso oggi il giorno pesa il minimo di 2 h (D-2.8, unità dello slot 0,25) ed è `overBudget` solo oltre quella quota |
| E9 | **Inizio periodo ignoto** | ciclo `periodLength = null`, resetsAt 10-27, x = 72 | giorni al reset 7; idx, proj, a, B, q, T, valutazione **—**; verdetto nessun pacing; v mostrato senza target; consiglio `nearReset` solo entro 2 giorni |
| E10 | **Mezza giornata** | S, venerdì `half`, 10:00, 4 h lavorate | e = min(0,5, 4/8) = 0,5; R scende di conseguenza |
| E11 | **Primo giorno di storico** | nessun punto storico | base: 0 se il periodo è iniziato oggi, altrimenti il valore attuale (il consumo prima della prima lettura è ignoto) |
| E12 | **Reset durante il giorno** | S, x₀ = 60, ora 3,5 | giorno di reset (D-3.35): x₀ = 0, used_today = 3,5, B = 100 / 9 = 11,11 (non 4,44); il delta del giorno è nullo (non attribuibile), anche se il nuovo conteggio chiude il giorno sopra 60 |
| E13 | **Giorno senza letture** | app chiusa tutto il martedì, ultimo valore salvato lun 60, prima lettura di mer 64 | la base di mer = ultimo valore di lun (60), quindi il delta di mer è 4 e include l'uso di mar; mar non ha punto né barra |
| E14 | **Finestra count senza totale** | usato 12, totale nullo | utilizzo —, nessun pacing (restano giorni e giorni lavorativi al reset e il grafico), mai scelta come critica rispetto a una con un valore |

---

## 6. Invarianti

- **I-1** Il target non supera mai il tetto: `T ≤ C`.
- **I-2** Il target non cresce mai perché il reset si avvicina: `T ≤ s_h`, e `T` non dipende da quante poche ore restano (solo `C` sì).
- **I-3** Un consiglio non chiede mai una riduzione del 100 % o più, né inferiore all'1 %; su una quota esaurita non si consiglia nulla.
- **I-4** Un valore mostrato non deriva mai da un altro valore arrotondato. I valori salvati mantengono la precisione piena; valori vivi e salvati si confrontano senza arrotondamento. Si arrotonda solo all'ultimo passaggio quando un valore viene mostrato, in snapshot.
- **I-5** Un valore che non esiste è nascosto, non mostrato come 0 (niente storico → niente valutazione, non cinque stelle; niente uso → niente ritmo).
- **I-6** Nulla di prospettico viene inventato per un inizio periodo ignoto o un reset mancante/passato.
- **I-7** Oggi non è mai giudicato come un giorno completato (valutazione, picco, serie); il budget di oggi è fisso durante il giorno.
- **I-8** `E + R = N`; `0 ≤ e ≤ u(oggi)`; `U ≥ R`.
- **I-9** La serie, il colore di una barra del grafico e il budget con cui si confronta sono lo stesso flag.
- **I-10** La proiezione non è mai limitata; il rimanente non è mai negativo; l'utilizzo non è mai limitato per la visualizzazione.
- **I-11** I giorni di calendario sono locali.
- **I-12** Un solo scrittore per ogni pezzo di stato (§7).
- **I-13** Senza offerte (o senza cambiamenti di fattore dentro la finestra) ogni grandezza è bit-identica al modello non ponderato: il codice prende il percorso semplice, `w = 1` ovunque, `X' = x`, e nessun campo dello storico appare.
- **I-14** Un'offerta di un solo fattore su tutta la finestra — anche una che finisce esattamente al reset — non cambia nulla: `N' = N`, `E' = E`, `R' = R`, `U' = U`, `X' = x`, e verdetto, proiezione, budget e ritmi sono gli stessi di nessuna offerta con le stesse percentuali (storico `work = fattore × delta`), su cicli di fatturazione, giorni mobili e ore mobili (OF-17).
- **I-15** `E' + R' = N'` e `0 ≤ R' ≤ N'`; le unità ponderate si sommano come le reali (I-8), anche su cambiamenti casuali durante oggi.
- **I-16** Con lavoro costante per unità lavorativa, la proiezione da qualsiasi momento del periodo uguaglia la percentuale finale reale della finestra (test di proprietà, piccola tolleranza).

---

## 7. Stato

Cosa è persistito, chi lo scrive, quando, con quale precisione. Tutto il resto di questo documento è **calcolato a ogni aggiornamento da questo stato e dalla risposta viva**, e mai salvato.

| Stato | Contenuto | Unico scrittore | Quando | Precisione | Letto da |
|---|---|---|---|---|---|
| `history.dailyUsage` | per account, finestra e giorno locale: `used` (ultimo valore del giorno), `dayStartUsed` (base), `reset` (la finestra si è azzerata durante il giorno, D-3.35; assente se no), `work` (quanto avrebbe consumato la finestra quel giorno senza offerte, #545; assente se nessun'offerta era in vigore quel giorno) | l'aggiornamento (`recordDailyUsage`) | il punto del giorno a ogni aggiornamento **fresco**; `dayStartUsed` fissato una volta alla creazione del punto; `reset` messo dall'aggiornamento che lo vede, poi mai tolto; `work` accumulato lettura per lettura, riavviato da un reset come `used`, mai negativo su un calo di rumore | precisione piena (esatta) | delta, grafico, valutazione, ritmo recente (`work/f0`, D-3.7), budget di oggi; `X'` (D-3.38) |
| `history.factorChanges` | per account e finestra: la funzione a gradini registrata del fattore dell'offerta in vigore, `{at, factor}`, omessa se vuota (#546, D-3.40): le voci a o prima dell'ultima lettura sono il passato, quelle dopo i cambiamenti noti dalle offerte di quella lettura | l'aggiornamento, attraverso `history.Record` | ogni lettura fresca: voci a o prima della lettura tenute, una aggiunta alla lettura se il fattore differisce dal valore della linea lì — sostituendo solo una voce allo stesso istante, ed eliminando una voce iniziale con fattore 1 — poi i cambiamenti futuri noti adesso dalle offerte; potata per la ritenzione giornaliera, tenendo sempre l'ultima voce prima del taglio; la prima voce di una finestra senza punti giornalieri è datata all'inizio del periodo quando è noto | timestamp esatti | il passato della linea f(t) (D-3.36); il futuro è sempre ricalcolato dalle offerte in mano |
| regola di `dayStartUsed` | ultimo valore del giorno prima se dentro il periodo e non sceso di più di 1 pp; 0 se il periodo è iniziato dopo o c'è stato un reset; senza storico 0 se il periodo è iniziato oggi, altrimenti il valore attuale | `updateDailyPoint` (pura) tramite lo stesso scrittore | alla creazione del punto del giorno | precisione piena (esatta) | B, used_today, intervallo di attività |
| `history.recentSamples` | `used` con timestamp per account e finestra, con il `factor` facoltativo (il fattore dell'offerta in vigore in quella lettura, #545; assente se 1) | l'aggiornamento (`recordRecentSample`) | solo un valore **appena letto** | precisione piena (esatta) | ritmo e tendenza istantanei (`× fattore / f0`, D-3.11/D-3.28), intervallo di attività |
| `history.lastGood` | ultima risposta grezza riuscita per account, offerte di quella lettura incluse (#545) | il percorso di lettura | a una lettura riuscita | esatta | mostrata come non aggiornata se una lettura fallisce |
| `meta.notifiedToday` | flag `<account>:pace:<day>` | il passo di notifica | quando una notifica parte | — | lo stesso passo; si tengono solo i flag di oggi |
| `meta.paceNotices` | per account, finestra e reset: l'ultimo scalino di eccesso notificato e il suo giorno, se il sottouso e l'avviso di quasi esaurita sono stati notificati (HYP#68) | il passo di notifica | quando parte una notifica di eccesso o sottouso; una finestra sotto 115 perde il suo scalino | — | lo stesso passo; una voce si toglie quando il suo reset è passato |
| Impostazioni account | orario, giorno di rinnovo manuale, host, …, le `offers` manuali (#545: fattore, finestre, inizio, fine; un'offerta del provider vince su una manuale sulla stessa finestra) | Impostazioni, attraverso il servizio (`PUT /api/v1/settings`, #337) | al salvataggio dell'utente | — | il fattore in vigore a ogni lettura e dopo now (la linea del tempo di D-3.36/D-3.40) |
| Cache insight locali | token per giorno, prima sessione del giorno | il core Go (`aipermiler-core insights claude`) | al massimo ogni pochi minuti | — | resa, causa, intervallo di attività |

Conservazione: punti giornalieri `retentionDays`; campioni tutto il giorno corrente e almeno 4 ore.

Regole: un calcolo **legge** lo stato e non lo scrive mai; lo snapshot inviato al renderer non è persistito; il renderer legge i valori e non li ricalcola (li formatta soltanto).

---

## 8. Casi di regressione (le issue che hanno portato qui)

| Issue | Cosa è andato storto | Caso | Atteso |
|---|---|---|---|
| #64 | budget/uso di oggi confrontati a precisioni diverse; il ripiego a percentuale intera di un provider letto come reset | B-2, B-3, B-4 | used_today 0,0049 (mostrato come 0,00); 0; 3,5 |
| #64 | il consiglio sulla valutazione dichiarava un rapporto diverso dal tooltip | R-1 + TP | `avgRatio` del consiglio = `avgRatio` della valutazione (1,26) |
| #72 | il target del misuratore arrivava a 331 %/h vicino al reset (quota rimanente su poche ore lavorative) | **G-12**, E2 | T = 0,57 (la quota equa), non 331; C = 331 è solo il tetto |
| #73 | il consiglio chiedeva «un ritmo inferiore del 100 %» su una quota esaurita | **TP-2**, TP-3, E3 | nessun consiglio |
| HYP#78 | una finestra mobile di 7 giorni veniva spostata a mezzanotte: la prima ora contava come giorno intero e le ultime 23 ore erano escluse | **T-15**: mer 14/10 23:00 → mer 21/10 23:00 locali; ora sab 17/10 18:38, orario disattivato | trascorsi **2,82** giorni, rimanenti **4,18**, al posto di 3,78 / 3,22; precisione completa 4058/1440 e 6022/1440 |
| #67 | indice di efficienza letto al contrario, stelle che premiavano il risparmio, un consiglio sulla valutazione accanto a una proiezione rossa | R-1…R-11, P-6, TP-5, TP-12 | ritmo percentuale (D-3.30), costanza simmetrica (D-3.22), consiglio `unused` |
| HYP#68 | la notifica fissa all'80 % avvisava tardi o mai (31 % della settimana dopo un giorno al 18 %, la finestra a 5 ore esaurita senza accorgersene) e non diceva mai che una quota sarebbe rimasta inutilizzata | OU-1…OU-9, RO-1…RO-4, UU-1…UU-5, AO-1…AO-4, NF-1…NF-11 | eccesso dal previsionale 115 a scalini di 10, con il momento di esaurimento; un ultimo avviso al 98 %; sottouso una volta per periodo |
| #361 | dopo il reset di una finestra di 5 ore il ritmo istantaneo leggeva 0 per circa un'ora mentre il consumo continuava (ancora prima del reset, delta negativo limitato a 0) | **G-5**, G-14…G-17 | il ritmo riparte dal primo campione dopo il reset; nullo finché non ha un secondo campione a 5 minuti di distanza |

---

## 9. Disallineamenti noti del codice TypeScript (input di #75)

Emersi scrivendo il modello, quando il pacing era ancora `budget.ts`; sono stati l'input del refactoring nel core Go (#75, concluso). Il pacing TypeScript e il suo script di parità sono stati poi rimossi (HYP#467): le voci qui sotto descrivono il codice di allora. Ogni voce dice se è stata corretta o tenuta come voluta; `cmd/pacingcheck` fallisce su una voce che non dice né l'una né l'altra.

1. **Target = tetto** (`sustainableHourlyRate` restituisce `C`): G-7 dà 0,87 invece di 0,57, G-12 dà 331 invece di 0,57. Solo il ripiego sul calendario evita il caso a zero ore. — risolto (#275): in Go `pace.Target` è `min(C, s_h)`, composto dallo snapshot (#322; G-12 ed E2 da capo a fondo).
2. **Target con inizio periodo ignoto** è il tetto di calendario (crediti una tantum); il modello non ne ha (I-6). — risolto (#322): senza inizio periodo lo snapshot non ha target (E9, I-6).
3. **Il consiglio `autonomy`** non ha limiti sulla riduzione: TP-2 mostra 100 %, TP-4 0 %. È calcolato su autonomia e giorni lavorativi *arrotondati* (TP-1: 8,4 / 8,6), non su quelli esatti (I-4). Corretto nel package Go `advice` (HYP#165): i limiti si controllano sulla riduzione mostrata, i parametri restano esatti. Da #341 l’app mostra il valore del Go; `budget.ts` resta solo per lo script di parità. — risolto (#165)
4. **Il rapporto del verdetto** è calcolato da `perUnit` e `idealPerUnit` già arrotondati a 0,01 (I-4): `ρ` ai limiti 0,95/1,05/0,5 può ribaltarsi. Il verdetto confronta `proj > 100` sul valore arrotondato a 0,1. — risolto (#164): il verdetto in Go legge `q`, `s` e proiezione esatti, e lo snapshot li passa senza arrotondarli (#322, I-4).
5. **Punto giornaliero scritto a ogni aggiornamento, anche non fresco** (il flag `fresh` vale solo per i campioni): il modello ha una sola regola, solo fresco (I-12). — risolto (#162): `history.Record` ignora le osservazioni non fresche, e lo snapshot passa la freschezza della risposta (#322; E5, I-12).
6. **Reset passato**: `sustainableHourlyRate` risponde `0` invece di «indefinito»; il misuratore allora si legge come «sempre oltre». — risolto (#275): `pace.Ceiling` è indefinito con il reset passato, quindi lo snapshot non ha target (#322; E5, I-6).
7. **Finestra mobile senza `resetsAt`** ripiega sulla regola di rinnovo manuale come fine periodo; privo di senso per una finestra mobile (E6). — risolto (#161): `quotaperiod.ResolvePeriod` dà alle finestre mobili solo il loro reset.
8. **Limiti dei giorni mobili troncati al giorno locale** (`startOfDay`): HYP#78 conta 3,78 trascorsi / 3,22 rimanenti invece di 2,82 / 4,18. Modello confermato (§1-2): conservare i timestamp mobili esatti e pesare la sovrapposizione di ogni giorno locale per la sua unità lavorativa, divisa per la durata di quel giorno (D-2.2); i cicli di fatturazione mantengono giorni locali interi. Implementato nel package Go `quotaperiod` (HYP#161); da #341 l’app mostra il valore del Go; `budget.ts` resta solo per lo script di parità. — risolto (#161)
9. ~~**`resolveRenewalDate` con giorno 29-31** traboccava nel mese seguente~~ — risolto (#111, N-6..N-9).
10. **`budget.ts` mescola** pacing a giorni, misuratore a ore, gestione dello storico, grafico, insight e consigli in un solo file; il modello suggerisce la divisione usata da questo documento (§2 tempo, §3.2-3.8 pacing, §3.6/3.9 orario, §3.11-3.12 storico, §3.14-3.15 consigli). — risolto (#75): i package Go `quotaperiod`, `history`, `pace`, `outlook` e `advice`, composti da `snapshot` (#322), e `insights` (#324).
11. **Orario disattivato in un giorno di cambio dell’ora legale**: `todayElapsedUnits` divide il tempo dalla mezzanotte per 24 ore, così in un giorno di 25 ore `e` supera 1 nell’ultima ora e `E + R` non è più uguale a `N` (I-8); in un giorno di 23 ore il giorno non arriva mai a 1. Trovato dalla verifica a tappeto degli invarianti dello snapshot (#322). — risolto (#322): in Go `quotaperiod` divide per la durata reale di quel giorno, sia per la frazione di calendario di oggi (D-2.3) sia per la sovrapposizione dei giorni mobili (D-2.2); da #341 l’app mostra il valore del Go; `budget.ts` resta solo per lo script di parità.
12. **Picco e media con un solo giorno completato**: `deltaStats` li mostra da un solo giorno, C-8 li nasconde (un giorno non dice più del proprio valore). Trovato dal confronto di parità (#325). — fixed (#165): il `advice.Summarize` Go segue C-8; da #341 l'app mostra il valore del Go; `budget.ts` resta solo per lo script di parità.
13. **Valutazione da valori arrotondati**: `efficiencyRating` prende i delta e le quote giornaliere arrotondati a 0,01 (`dailyDeltas`) e poi ne media i rapporti (I-4): `avgRatio` differisce alla seconda cifra e una stella può cambiare al limite. Trovato dal confronto di parità (#325). — fixed (#165): il `advice.Rate` Go lavora sui valori esatti; da #341 l'app mostra il valore del Go; `budget.ts` resta solo per lo script di parità.
14. **Ritmo recente su giorni locali interi nelle finestre mobili**: `recentPacePerUnit` dà un'unità intera al giorno in cui la finestra mobile è iniziata e conta anche i giorni prima del suo inizio, così un'ora del primo giorno senza consumo abbassa il ritmo recente (HYP#78: RP-1 dà 7 invece di 10,29, RP-2 4,67 invece di 8,64). Implementato nel package Go `pace` (D-3.7); da #341 l'app mostra il valore del Go; `budget.ts` resta solo per lo script di parità. L'altro lato, voluto: subito dopo un reset mobile i giorni della finestra precedente non smorzano più il ritmo, quindi finché due giorni dentro la finestra non sono completi proiezione e autonomia poggiano solo sulla media del periodo (nel frattempo verdetto e consigli sono preliminari, E < 2). — risolto (#78)
15. **Ritmo istantaneo dopo un reset**: `instantaneousRate` limita a 0 il delta negativo, quindi il ritmo legge 0 per circa un'ora dopo ogni reset di una finestra di 5 ore (G-5 dà 0 invece di 3). Implementato nel package Go `pace` (D-3.11); da #341 l'app mostra il valore del Go; `budget.ts` resta solo per lo script di parità. — risolto (#361)
16. **Ritmo percentuale, costanza, consiglio `unused`** (HYP#67): `budget.ts` tiene l'indice di efficienza, la vecchia valutazione che premiava il risparmio e il consiglio `rating`; gli scenari di parità elencano la loro differenza sulla valutazione. L'app mostra i valori del Go; `budget.ts` resta solo per lo script di parità. — voluto (#67)
17. **Uso in un giorno libero e oggi nelle finestre a giorni mobili** (#438): `budget.ts` dà a un giorno libero unità 0 qualunque cosa vi si sia usata, quindi una sessione nel fine settimana divide per un tempo trascorso quasi nullo (GLM, 2026-12-07: ritmo 850%), e conta oggi nelle finestre a giorni mobili come la frazione di calendario. — fixed (#443, #444): il `quotaperiod` Go pesa un giorno libero con attività (D-2.8) e conta oggi nei giorni mobili come D-2.3; `budget.ts` resta solo per lo script di parità, i cui scenari elencano le differenze risultanti come volute.
18. **Grafico delle finestre a giorni mobili su giorni locali interi** (#329): il grafico (`budget.ts`, e apposta il port Go di #328) prendeva il periodo a giorni locali interi, quindi l'ultimo giorno, parziale, di una finestra mobile non aveva budget e non era mai oltre, i giorni passati dividevano per giorni interi (14,37 mostrato come 16,67) e il primo giorno, con un'ora dentro, valeva un'unità intera; anche il budget di oggi `B` prendeva l'unità intera di oggi, quindi nell'ultimo giorno, parziale, superava ciò che restava. — fixed (#329): `advice.Chart` in Go pesa la sovrapposizione di ogni giorno con la finestra (D-3.23, C-14..C-17) e `B` prende la parte di oggi dentro la finestra (D-3.15, B-10, B-11); `budget.ts` resta solo per lo script di parità, i cui scenari elencano le differenze come volute.
19. **Un giorno senza mezzanotte** (#363): dove l'ora legale inizia a mezzanotte (America/Santiago, 2026-09-06) il giorno non ha le 00:00, e il core Go prendeva come inizio le 23:00 del giorno prima: le unità di una finestra a giorni mobili non finivano mai, un ciclo di fatturazione contava quel giorno due volte e il suo punto giornaliero portava la data del giorno prima. — risolto (#363): un giorno locale inizia al suo primo istante esistente (`quotaperiod.DayStart`), lì le 01:00, e dura 23 ore.

---

## 10. Decisioni da confermare in revisione

- **D1** `T = min(C, s_h)` (la quota oraria equa limita il target). Alternativa: `T = C` con un minimo sulle ore rimaste. Il limite è l'unica regola che soddisfa I-2 per qualsiasi `H`.
- **D2** Nessun target con inizio periodo ignoto (i crediti una tantum perdono il target che hanno oggi).
- **D3** Una quota esaurita non mostra alcun consiglio, e la proiezione resta senza limite.
- **D4** I punti giornalieri si scrivono solo da dati freschi.
- **D5** Reset passato: quantità prospettiche nascoste fino a una lettura fresca.
- **D6** Soglie della valutazione e tetto 3×, banda ±5 %, 0,5×, rapporto di ritmo 1,5× e limite preliminare di 2 unità restano come sono (la taratura è #28, dopo l'uso reale).
