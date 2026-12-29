# Gestione Casa

Programma Windows (Go + WebView2) per gestire le ricette, comporre il menu e ricavarne la lista della spesa.

- **Calendario**: vista settimana o mese. *Genera menu* sceglie una ricetta a pranzo e una a cena per 1-31 giorni. Un clic su un pasto permette di cambiarlo, bloccarlo o svuotarlo.
- **Ricette**: ingredienti con quantità facoltativa, porzioni, categoria, adatta a pranzo, cena o entrambi.
- **Lista della spesa**: somma gli ingredienti del periodo in base alle persone; voci da spuntare e copia come testo.
- **Menu preferiti**: settimane salvate da riusare a partire da una data qualsiasi.
- **Storico**: menu delle settimane passate e di quella corrente.
- **Legenda colori**: categorie delle ricette e relativi colori.
- **Parametri**: tema, persone, porzioni, cartella dei dati.

## Come viene scelto il menu

A caso, senza ripetizioni finché bastano le ricette adatte. Se sono poche si ripetono, evitando per quanto possibile lo stesso giorno e quelli vicini. Le ricette usate nei 14 giorni precedenti vengono scelte solo se non ce ne sono altre.

## Dati

File JSON nella cartella scelta in Parametri (predefinita `%USERPROFILE%\Gestione-Casa-Dati`): `categorie.json`, `ricette.json`, `calendario.json`, `preferiti.json`, `spesa.json`. Di ognuno resta la versione precedente in `.bak`. Un file danneggiato viene segnalato e mai sovrascritto.

I file vengono riletti a ogni operazione, quindi la cartella può essere sincronizzata (es. Google Drive). Non c'è però gestione dei conflitti: evitare di modificare i dati da due PC nello stesso momento.

Le preferenze del PC sono in `%APPDATA%\gestione-casa\config.json`.

## Compilazione

    go test ./...
    go build -trimpath -ldflags "-s -w -H windowsgui" -o gestione-casa.exe .
