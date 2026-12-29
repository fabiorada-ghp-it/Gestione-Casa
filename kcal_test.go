package main

import (
	"math"
	"testing"
)

func TestCercaAlimento(t *testing.T) {
	for nome, want := range map[string]string{
		"Pasta": "pasta", "Pasta, riso o cereali": "pasta", "Olio extravergine di oliva": "olio extravergine di oliva",
		"olio di semi": "olio di semi", "Verdure (porzioni)": "verdure", "Carne bianca o rossa": "carne bianca",
		"Pesce in scatola (porzioni)": "pesce in scatola", "Aceto di mele": "aceto di mele", "Latte di mandorla": "latte di mandorla",
		"Petto di pollo a fette": "petto di pollo", "Cubetti Prosciutto": "prosciutto", "Caffè decaffeinato (tazzine)": "caffè decaffeinato",
		"Pesche": "pesche", "Pesce": "pesce", "Pane integrale": "pane integrale", "Tonno sott'olio": "tonno sott'olio",
		"Legumi decorticati cotti": "legumi", "Marmellata senza zuccheri aggiunti": "marmellata senza zuccheri aggiunti", "Xyz": "", "": "",
	} {
		got := ""
		if a := cercaAlimento(nome); a != nil {
			got = a.nome
		}
		if got != want {
			t.Errorf("%q: %q invece di %q", nome, got, want)
		}
	}
}

func TestEnergia(t *testing.T) {
	d := &Dati{Alimenti: map[string]float64{"pasta|g": 350}}
	v := func(f float64) *float64 { return &f }
	for _, c := range []struct {
		r        RigaKcal
		kcal     float64
		parziale bool
	}{
		{RigaKcal{Ingrediente: Ingrediente{"Pasta", 60, "g"}}, 210, false}, // valore dell'utente
		{RigaKcal{Ingrediente: Ingrediente{"Pasta", 60, "g"}, Modificato: true}, 222.6, false},
		{RigaKcal{Ingrediente: Ingrediente{"Pasta", 0.06, "kg"}, Modificato: true, Valore: v(300)}, 180, false},
		{RigaKcal{Ingrediente: Ingrediente{"Uova", 2, "pz"}}, 157.3, false},
		{RigaKcal{Ingrediente: Ingrediente{"Uova", 2, ""}}, 157.3, false},
		{RigaKcal{Ingrediente: Ingrediente{"Olio", 1, "cucchiai"}}, 119.34, false},
		{RigaKcal{Ingrediente: Ingrediente{"Olio", 15, "ml"}}, 119.34, false},
		{RigaKcal{Ingrediente: Ingrediente{"Latte", 0.5, "l"}}, 305, false},
		{RigaKcal{Ingrediente: Ingrediente{"Sale", 0, "q.b."}}, 0, false},
		{RigaKcal{Ingrediente: Ingrediente{"Olio", 0, "q.b."}}, 0, true},
		{RigaKcal{Ingrediente: Ingrediente{"Prosciutto", 1, "pz"}}, 0, true}, // peso del pezzo non noto
		{RigaKcal{Ingrediente: Ingrediente{"Xyz", 10, "g"}}, 0, true},
		{RigaKcal{}, 0, false},
	} {
		_, e := d.energia([]RigaKcal{c.r})
		if math.Abs(e.Totale-c.kcal) > 0.01 || e.Parziale != c.parziale {
			t.Errorf("%+v: %+v", c.r, e)
		}
	}
}

func TestKcalSalvate(t *testing.T) {
	a := appProva(t)
	salva := func(id string, k ...m) Stato {
		return esegui(t, a, "ricetta.salva", m{"id": id, "nome": "R", "porzioni": 2, "adattaA": cena,
			"ingredienti": []m{{"nome": "Pasta", "quantita": 200, "unita": "g"}}, "kcal": k}).(Stato)
	}
	s := salva("")
	id := s.Ricette[0].ID
	if s.Energia[id] != (Energia{Totale: 371}) {
		t.Fatalf("%+v", s.Energia)
	}
	if s = salva(id, m{"nome": " PASTA ", "unita": "kg", "modificato": true, "valore": 350}); s.Energia[id].Totale != 350 {
		t.Fatalf("%+v", s.Energia)
	}
	if s = salva(id); s.Energia[id].Totale != 350 {
		t.Fatal("valore perso senza modifiche")
	}
	if s = salva(id, m{"nome": "Pasta", "unita": "g", "modificato": true, "valore": nil}); s.Energia[id].Totale != 371 || len(s.Alimenti) != 0 {
		t.Fatalf("%+v", s.Energia)
	}
	if _, err := a.handle("ricetta.salva", []byte(`{"nome":"Z","porzioni":2,"adattaA":"cena","kcal":[{"nome":"a","unita":"g","modificato":true,"valore":-1}]}`)); err == nil {
		t.Fatal("kcal negative accettate")
	}
}
