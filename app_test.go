package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func rnd(n int) *rand.Rand { return rand.New(rand.NewPCG(uint64(n), 1)) }

func archivio(pr, ce, en int) *Dati {
	d := &Dati{Spunte: map[string][]string{}}
	for tipo, n := range map[string]int{pranzo: pr, cena: ce, entrambi: en} {
		for i := range n {
			id := fmt.Sprint(tipo, i)
			d.Ricette = append(d.Ricette, Ricetta{ID: id, Nome: id, Porzioni: 2, AdattaA: tipo})
		}
	}
	return d
}

func usi(d *Dati) map[string]int {
	m := map[string]int{}
	for _, p := range d.Calendario.Pasti {
		m[p.RicettaID]++
	}
	return m
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestNessunaRipetizioneSeBastano(t *testing.T) {
	for _, c := range [][3]int{{0, 0, 14}, {7, 7, 0}, {3, 7, 4}, {7, 0, 7}, {1, 5, 8}} {
		for seed := range 30 {
			d := archivio(c[0], c[1], c[2])
			ok(t, d.genera("2026-12-28", 7, 2, rnd(seed)))
			if len(d.Calendario.Pasti) != 14 || len(usi(d)) != 14 {
				t.Fatalf("%v seed %d: %d pasti, %d ricette diverse", c, seed, len(d.Calendario.Pasti), len(usi(d)))
			}
			for _, p := range d.Calendario.Pasti {
				if !d.ricetta(p.RicettaID).adatta(p.Tipo) {
					t.Fatalf("%s non adatta a %s", p.RicettaID, p.Tipo)
				}
			}
		}
	}
}

func TestPocheRicetteDistanziate(t *testing.T) {
	for seed := range 30 {
		d := archivio(0, 0, 6)
		ok(t, d.genera("2026-12-28", 7, 2, rnd(seed)))
		g := map[string][]string{}
		for _, p := range d.Calendario.Pasti {
			g[p.Data] = append(g[p.Data], p.RicettaID)
		}
		for data, r := range g {
			if r[0] == r[1] {
				t.Fatalf("seed %d: stessa ricetta due volte il %s", seed, data)
			}
		}
		for id, n := range usi(d) {
			if n > 3 {
				t.Fatalf("%s usata %d volte", id, n)
			}
		}
	}
	d := archivio(0, 0, 1) // una sola ricetta: si ripete senza errori
	ok(t, d.genera("2026-12-28", 31, 2, rnd(1)))
}

func TestEvitaRicetteRecenti(t *testing.T) {
	d := archivio(0, 0, 28)
	ok(t, d.genera("2026-12-21", 7, 2, rnd(1)))
	ok(t, d.genera("2026-12-28", 7, 2, rnd(2)))
	if len(usi(d)) != 28 {
		t.Fatalf("ricette diverse in due settimane: %d", len(usi(d)))
	}
}

func TestBloccati(t *testing.T) {
	d := archivio(0, 0, 14)
	fisso := Pasto{Data: "2026-12-30", Tipo: cena, RicettaID: "entrambi3", Persone: 5, Bloccato: true}
	d.mettiPasto(fisso)
	for seed := range 20 {
		ok(t, d.genera("2026-12-28", 7, 2, rnd(seed)))
		if *d.pasto("2026-12-30", cena) != fisso {
			t.Fatal("pasto bloccato modificato")
		}
		if usi(d)["entrambi3"] != 1 {
			t.Fatal("la ricetta bloccata è stata ripetuta")
		}
	}
}

func TestColazione(t *testing.T) {
	d := archivio(0, 0, 14)
	// Senza ricette da colazione quella messa a mano resta e non va confermata.
	d.mettiPasto(Pasto{Data: "2026-12-28", Tipo: colazione, RicettaID: "entrambi0", Persone: 2})
	posti, err := d.postiMenu("2026-12-28", 7)
	ok(t, err)
	if len(posti) != 14 || d.daSostituire(posti) != 0 {
		t.Fatal("colazione inclusa senza ricette adatte")
	}
	ok(t, d.genera("2026-12-28", 7, 2, rnd(1)))
	if p := d.pasto("2026-12-28", colazione); p == nil || p.RicettaID != "entrambi0" || len(d.Calendario.Pasti) != 15 {
		t.Fatal("colazione modificata")
	}

	ok(t, d.salvaRicetta(Ricetta{Nome: "Latte e biscotti", Porzioni: 2, AdattaA: colazione}))
	ok(t, d.salvaRicetta(Ricetta{Nome: "Yogurt", Porzioni: 2, AdattaA: colazione}))
	ok(t, d.genera("2026-12-28", 7, 2, rnd(1)))
	if len(d.Calendario.Pasti) != 21 || len(usi(d)) != 16 {
		t.Fatalf("%d pasti, %d ricette diverse", len(d.Calendario.Pasti), len(usi(d)))
	}
	for i, p := range d.Calendario.Pasti {
		if p.Tipo != tipiPasto[i%3] {
			t.Fatal("ordine dei pasti errato", i, p.Tipo)
		}
		if (d.ricetta(p.RicettaID).AdattaA == colazione) != (p.Tipo == colazione) {
			t.Fatalf("%s non adatta a %s", p.RicettaID, p.Tipo)
		}
	}
}

func TestEliminaMenu(t *testing.T) {
	a := appProva(t)
	d := archivio(0, 0, 3)
	for _, data := range []string{"2026-12-27", "2026-12-28", "2027-01-03", "2027-01-04"} {
		d.mettiPasto(Pasto{Data: data, Tipo: pranzo, RicettaID: "entrambi0", Persone: 2, Bloccato: data == "2027-01-03"})
	}
	d.Calendario.Ultimo = &Intervallo{"2026-12-28", "2027-01-03"}
	ok(t, d.salva(a.dir(), tuttiIFile...))
	s := esegui(t, a, "menu.elimina", m{"da": "2026-12-28", "a": "2027-01-03"}).(Stato)
	p := s.Calendario.Pasti
	if len(p) != 2 || p[0].Data != "2026-12-27" || p[1].Data != "2027-01-04" || s.Calendario.Ultimo != nil || len(s.Ricette) != 3 {
		t.Fatalf("%+v", s.Calendario)
	}
	for _, arg := range []string{`{"da":"2026-12-28","a":"2027-01-03"}`, `{}`} {
		if _, err := a.handle("menu.elimina", []byte(arg)); err == nil {
			t.Fatal("errore atteso per", arg)
		}
	}
}

func TestRicetteInsufficienti(t *testing.T) {
	d := archivio(3, 0, 0)
	d.mettiPasto(Pasto{Data: "2026-12-28", Tipo: pranzo, RicettaID: "pranzo0", Persone: 2})
	prima := fmt.Sprint(d.Calendario)
	if err := d.genera("2026-12-28", 7, 2, rnd(1)); err == nil || !strings.Contains(err.Error(), "cena") {
		t.Fatal(err)
	}
	if fmt.Sprint(d.Calendario) != prima {
		t.Fatal("dati modificati nonostante l'errore")
	}
	for _, g := range []int{0, 32} {
		if d.genera("2026-12-28", g, 2, rnd(1)) == nil {
			t.Fatal("giorni non validi accettati", g)
		}
	}
}

func TestSpesa(t *testing.T) {
	d := &Dati{Spunte: map[string][]string{}, Ricette: []Ricetta{
		{ID: "a", Nome: "A", Porzioni: 4, AdattaA: entrambi, Ingredienti: []Ingrediente{
			{"Farina", 1, "kg"}, {"Latte", 250, "ml"}, {"Uova", 3, "pz"}, {"Sale", 0, "q.b."}, {"Olio", 2, "cucchiai"}}},
		{ID: "b", Nome: "B", Porzioni: 2, AdattaA: entrambi, Ingredienti: []Ingrediente{
			{" farina ", 700, "g"}, {"Latte", 1, "l"}, {"sale", 0, ""}, {"Olio", 50, "ml"}}},
	}}
	d.mettiPasto(Pasto{Data: "2026-12-28", Tipo: pranzo, RicettaID: "a", Persone: 2})
	d.mettiPasto(Pasto{Data: "2026-12-29", Tipo: cena, RicettaID: "b", Persone: 2})
	d.mettiPasto(Pasto{Data: "2027-01-05", Tipo: cena, RicettaID: "b", Persone: 2}) // fuori periodo
	d.spunta("2026-12-28", "2027-01-03", "farina|g", true)
	s, err := d.spesa("2026-12-28", "2027-01-03")
	ok(t, err)
	got := map[string]string{}
	for _, v := range s.Voci {
		got[v.Chiave] = v.Quantita
		if v.Preso != (v.Chiave == "farina|g") {
			t.Error("spunta errata", v.Chiave)
		}
	}
	want := map[string]string{"farina|g": "1,2 kg", "latte|ml": "1,13 l", "uova|pz": "2 pz", "sale|nessuna": "", "olio|cucchiai": "1 cucchiai", "olio|ml": "50 ml"}
	if !reflect.DeepEqual(got, want) || s.Pasti != 2 {
		t.Fatalf("%v pasti=%d", got, s.Pasti)
	}
}

func appProva(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a, err := nuovaApp(filepath.Join(dir, "cfg", "config.json"), filepath.Join(dir, "dati"))
	ok(t, err)
	a.adesso = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC) }
	return a
}

func esegui(t *testing.T, a *App, cmd string, arg any) any {
	t.Helper()
	b, _ := json.Marshal(arg)
	v, err := a.handle(cmd, b)
	if err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
	return v
}

type m = map[string]any

func TestFlussoCompleto(t *testing.T) {
	a := appProva(t)
	s := esegui(t, a, "stato", nil).(Stato)
	cat := s.Categorie[0].ID
	for i := range 14 {
		esegui(t, a, "ricetta.salva", m{"nome": fmt.Sprint("R", i), "categoriaId": cat, "porzioni": 2, "adattaA": entrambi,
			"ingredienti": []m{{"nome": "Riso", "quantita": 100, "unita": "g"}}})
	}
	gen := m{"inizio": "2026-12-28", "giorni": 7, "persone": 2}
	s = esegui(t, a, "menu.genera", gen).(Stato)
	if c := esegui(t, a, "menu.genera", gen).(conferma); c.DaConfermare != 14 {
		t.Fatal(c)
	}
	esegui(t, a, "preferito.salva", m{"nome": "Natale", "da": "2026-12-28", "a": "2027-01-03"})
	s = esegui(t, a, "preferito.applica", m{"id": esegui(t, a, "stato", nil).(Stato).Preferiti[0].ID, "inizio": "2027-01-04"}).(Stato)
	p := s.Calendario.Pasti
	if len(p) != 28 {
		t.Fatal(len(p))
	}
	for i := range 14 {
		if p[i].RicettaID != p[i+14].RicettaID || p[i].Tipo != p[i+14].Tipo {
			t.Fatal("il preferito non coincide", i)
		}
	}
	if sp := esegui(t, a, "spesa", m{"da": "2027-01-04", "a": "2027-01-10"}).(*Spesa); len(sp.Voci) != 1 || sp.Voci[0].Quantita != "1,4 kg" {
		t.Fatalf("%+v", sp)
	}

	// Eliminazioni: lo storico (il 28) resta, i pasti da oggi si svuotano.
	id := p[0].RicettaID
	s = esegui(t, a, "ricetta.elimina", m{"id": id}).(Stato)
	if len(s.Calendario.Pasti) != 27 || s.Calendario.Pasti[0].Nome == "" || len(s.Preferiti[0].Pasti) != 13 {
		t.Fatalf("%d pasti, %+v", len(s.Calendario.Pasti), s.Calendario.Pasti[0])
	}
	s = esegui(t, a, "categoria.elimina", m{"id": cat}).(Stato)
	if len(s.Categorie) != 4 || s.Ricette[0].CategoriaID != "" {
		t.Fatal("categoria non eliminata")
	}

	// Riavvio.
	esegui(t, a, "param.salva", m{"tema": "dark", "persone": 3, "porzioni": 4})
	b, err := nuovaApp(a.cfgPath, a.predefinita)
	ok(t, err)
	b.adesso = a.adesso
	s2 := esegui(t, b, "stato", nil).(Stato)
	if !reflect.DeepEqual(s2.Dati, s.Dati) || s2.Config != (Config{Tema: "dark", Persone: 3, Porzioni: 4}) {
		t.Fatal("dati diversi dopo il riavvio")
	}
}

func TestFileDanneggiato(t *testing.T) {
	a := appProva(t)
	esegui(t, a, "ricetta.salva", m{"nome": "R", "porzioni": 2, "adattaA": cena})
	f := filepath.Join(a.dir(), fRicette)
	ok(t, os.WriteFile(f, []byte("{rotto"), 0o600))
	if s := esegui(t, a, "stato", nil).(Stato); s.Errore == "" {
		t.Fatal("errore non segnalato")
	}
	if _, err := a.handle("ricetta.salva", []byte(`{"nome":"X","porzioni":2,"adattaA":"cena"}`)); err == nil {
		t.Fatal("salvataggio consentito")
	}
	if b, _ := os.ReadFile(f); string(b) != "{rotto" {
		t.Fatal("file danneggiato sovrascritto")
	}
}

func TestCartellaPredefinita(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "gestione-casa.exe")
	if d := cartellaPredefinita(exe, "casa"); d != filepath.Join("casa", "Gestione-Casa-Dati") {
		t.Fatal(d)
	}
	ok(t, os.Mkdir(filepath.Join(dir, "dati"), 0o700))
	if d := cartellaPredefinita(exe, "casa"); d != filepath.Join(dir, "dati") {
		t.Fatal(d)
	}
}

func TestCambioCartella(t *testing.T) {
	a := appProva(t)
	esegui(t, a, "ricetta.salva", m{"nome": "Mia", "porzioni": 2, "adattaA": cena})
	vuota, piena := t.TempDir(), t.TempDir()
	altro := archivio(2, 0, 0)
	ok(t, altro.salva(piena, tuttiIFile...))
	a.scegli = func(string) (string, error) { return vuota, nil }
	if s := esegui(t, a, "param.cartella", nil).(Stato); s.Cartella != vuota || len(s.Ricette) != 1 {
		t.Fatalf("copia non riuscita: %+v", s)
	}
	a.scegli = func(string) (string, error) { return piena, nil }
	if s := esegui(t, a, "param.cartella", nil).(Stato); s.Cartella != piena || len(s.Ricette) != 2 {
		t.Fatalf("archivio esistente non usato: %+v", s)
	}
	if d, err := carica(vuota); err != nil || d.Ricette[0].Nome != "Mia" {
		t.Fatal("cartella precedente modificata")
	}
}
