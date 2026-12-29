# Gestione Casa

Programma Windows (Go + WebView2) per gestire le ricette, comporre il menu e ricavarne la lista della spesa.

- **Calendario**: vista settimana o mese. *Genera menu* sceglie una ricetta a colazione, una a pranzo e una a cena per 1-31 giorni (la colazione solo se esiste almeno una ricetta adatta). Un clic su un pasto permette di cambiarlo, bloccarlo o svuotarlo. Mostra le kcal a persona di ogni giorno e della settimana. *Cancella settimana* toglie tutti i pasti della settimana aperta.
- **Ricette**: ingredienti con quantità facoltativa, porzioni, categoria, adatta a colazione, pranzo, cena o pranzo e cena; kcal per ingrediente, totali e a porzione.
- **Lista della spesa**: somma gli ingredienti del periodo in base alle persone; voci da spuntare e copia come testo.
- **Menu preferiti**: settimane salvate da riusare a partire da una data qualsiasi.
- **Storico**: menu delle settimane passate e di quella corrente.
- **Legenda colori**: categorie delle ricette e relativi colori.
- **Parametri**: tema, persone, porzioni, cartella dei dati.

## Come viene scelto il menu

A caso, senza ripetizioni finché bastano le ricette adatte. Se sono poche si ripetono, evitando per quanto possibile lo stesso giorno e quelli vicini. Le ricette usate nei 14 giorni precedenti vengono scelte solo se non ce ne sono altre.

## Dati

File JSON nella cartella scelta in Parametri (predefinita: `dati` accanto all'exe se esiste, altrimenti `%USERPROFILE%\Gestione-Casa-Dati`): `categorie.json`, `ricette.json`, `calendario.json`, `preferiti.json`, `spesa.json`, `alimenti.json` (kcal scritte a mano). Di ognuno resta la versione precedente in `.bak`. Un file danneggiato viene segnalato e mai sovrascritto.

I file vengono riletti a ogni operazione, quindi la cartella può essere sincronizzata (es. Google Drive). Non c'è però gestione dei conflitti: evitare di modificare i dati da due PC nello stesso momento.

Le preferenze del PC sono in `%APPDATA%\gestione-casa\config.json`.

## Valori energetici

Indicativi, non adatti a un uso medico. La tabella interna `alimenti.tsv` usa le kcal per 100 g di *U.S. Department of Agriculture, Agricultural Research Service. FoodData Central, SR Legacy, 2018. fdc.nal.usda.gov* (dominio pubblico, CC0); le voci generiche e i pesi di pezzi e cucchiai sono stime. Il valore scritto in una ricetta vale per tutti gli ingredienti con lo stesso nome e tipo di unità. Gli ingredienti senza quantità o senza valore restano fuori e il totale è segnato come parziale ("+").

I legumi senza altre indicazioni sono considerati cotti; pasta, riso, carne e pesce a crudo.

## Compilazione

    go test ./...
    go build -trimpath -ldflags "-s -w -H windowsgui" -o gestione-casa.exe .
