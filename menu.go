package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
)

// giorniRecenti: le ricette usate in questo periodo prima del menu vengono
// scelte solo se non ce ne sono altre.
const giorniRecenti = 14

type posto struct {
	giorno int // rispetto al primo giorno
	data   string
	tipo   string
}

// daSostituire conta i pasti non bloccati che verrebbero sovrascritti.
func (d *Dati) daSostituire(posti []posto) (n int) {
	for _, s := range posti {
		if p := d.pasto(s.data, s.tipo); p != nil && !p.Bloccato {
			n++
		}
	}
	return n
}

// postiMenu elenca i pasti da comporre. La colazione è facoltativa: senza
// ricette adatte viene lasciata com'è.
func (d *Dati) postiMenu(inizio string, giorni int) ([]posto, error) {
	t, err := leggiData(inizio)
	if err != nil {
		return nil, err
	}
	if giorni < 1 || giorni > 31 {
		return nil, errors.New("numero di giorni: da 1 a 31")
	}
	conColazione := slices.ContainsFunc(d.Ricette, func(r Ricetta) bool { return r.adatta(colazione) })
	var out []posto
	for g := range giorni {
		for _, tipo := range tipiPasto {
			if tipo == colazione && !conColazione {
				continue
			}
			out = append(out, posto{g, t.AddDate(0, 0, g).Format(formatoData), tipo})
		}
	}
	return out, nil
}

// genera compone il menu. In caso di errore i dati non cambiano.
func (d *Dati) genera(inizio string, giorni, persone int, rnd *rand.Rand) error {
	posti, err := d.postiMenu(inizio, giorni)
	if err != nil {
		return err
	}
	if err := controllaPersone(persone); err != nil {
		return err
	}
	var liberi []posto
	for _, s := range posti {
		if p := d.pasto(s.data, s.tipo); p == nil || !p.Bloccato {
			liberi = append(liberi, s)
		}
	}
	if len(liberi) == 0 {
		return errors.New("tutti i pasti del periodo sono bloccati")
	}
	for _, tipo := range tipiPasto {
		serve := slices.ContainsFunc(liberi, func(s posto) bool { return s.tipo == tipo })
		if serve && !slices.ContainsFunc(d.Ricette, func(r Ricetta) bool { return r.adatta(tipo) }) {
			return fmt.Errorf("non ci sono ricette adatte a %s: aggiungine almeno una", tipo)
		}
	}

	// Pasti che restano: servono per non ripetere le stesse ricette.
	t0, _ := leggiData(inizio)
	usiFissi, fissi, recenti := map[string]int{}, map[int][]string{}, map[string]bool{}
	for _, p := range d.Calendario.Pasti {
		t, err := leggiData(p.Data)
		if err != nil {
			continue
		}
		g := int(t.Sub(t0) / (24 * time.Hour))
		dentro := g >= 0 && g < giorni
		if slices.ContainsFunc(liberi, func(s posto) bool { return s.data == p.Data && s.tipo == p.Tipo }) { // verrà sostituito
			continue
		}
		if dentro {
			usiFissi[p.RicettaID]++
		}
		if g < 0 && g >= -giorniRecenti {
			recenti[p.RicettaID] = true
		}
		fissi[g] = append(fissi[g], p.RicettaID)
	}

	// Più tentativi casuali, si tiene il migliore. Metà dei tentativi usa prima
	// le ricette adatte a un solo pasto, per non consumare quelle "entrambi".
	var scelta []string
	migliore := [3]int{1 << 30}
	for n := range 200 {
		s, voto := d.tentativo(liberi, usiFissi, fissi, recenti, n%2 == 1, rnd)
		if slices.Compare(voto[:], migliore[:]) < 0 {
			scelta, migliore = s, voto
		}
		if migliore == [3]int{} {
			break
		}
	}
	for i, s := range liberi {
		d.mettiPasto(Pasto{Data: s.data, Tipo: s.tipo, RicettaID: scelta[i], Persone: persone})
	}
	d.Calendario.Ultimo = &Intervallo{posti[0].data, posti[len(posti)-1].data}
	return nil
}

// tentativo restituisce una ricetta per ogni posto e il voto (più basso è
// meglio): ripetizioni nel menu, ripetizioni in giorni vicini, usi recenti.
func (d *Dati) tentativo(liberi []posto, usiFissi map[string]int, fissi map[int][]string, recenti map[string]bool,
	primaEsclusive bool, rnd *rand.Rand) ([]string, [3]int) {
	usi, giorni := map[string]int{}, map[int][]string{}
	for k, v := range usiFissi {
		usi[k] = v
	}
	for k, v := range fissi {
		giorni[k] = slices.Clone(v)
	}
	var voto [3]int
	out := make([]string, len(liberi))
	for i, s := range liberi {
		vicina := func(id string) bool {
			return slices.Contains(giorni[s.giorno], id) || slices.Contains(giorni[s.giorno-1], id) || slices.Contains(giorni[s.giorno+1], id)
		}
		var cand []Ricetta
		minUsi := 1 << 30
		for _, r := range d.Ricette {
			if !r.adatta(s.tipo) {
				continue
			}
			if u := usi[r.ID]; u < minUsi {
				minUsi, cand = u, nil
			}
			if usi[r.ID] == minUsi {
				cand = append(cand, r)
			}
		}
		cand = preferisci(cand, func(r Ricetta) bool { return !vicina(r.ID) })
		if primaEsclusive {
			cand = preferisci(cand, func(r Ricetta) bool { return r.AdattaA != entrambi })
		}
		cand = preferisci(cand, func(r Ricetta) bool { return !recenti[r.ID] })
		id := cand[rnd.IntN(len(cand))].ID
		if usi[id] > 0 {
			voto[0]++
		}
		if vicina(id) {
			voto[1]++
		}
		if recenti[id] {
			voto[2]++
		}
		usi[id]++
		giorni[s.giorno] = append(giorni[s.giorno], id)
		out[i] = id
	}
	return out, voto
}

// preferisci filtra le ricette, ma se non ne resta nessuna le tiene tutte.
func preferisci(in []Ricetta, ok func(Ricetta) bool) []Ricetta {
	var out []Ricetta
	for _, r := range in {
		if ok(r) {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return in
	}
	return out
}

// eliminaMenu toglie dal calendario tutti i pasti da da ad a compresi, anche bloccati.
func (d *Dati) eliminaMenu(da, a string) error {
	for _, s := range []string{da, a} {
		if _, err := leggiData(s); err != nil {
			return err
		}
	}
	n := len(d.Calendario.Pasti)
	d.Calendario.Pasti = slices.DeleteFunc(d.Calendario.Pasti, func(p Pasto) bool { return p.Data >= da && p.Data <= a })
	if len(d.Calendario.Pasti) == n {
		return errors.New("in questo periodo non ci sono pasti da eliminare")
	}
	// L'ultimo menu generato non serve più se non ne resta nessun pasto.
	if u := d.Calendario.Ultimo; u != nil && !slices.ContainsFunc(d.Calendario.Pasti, func(p Pasto) bool { return p.Data >= u.Da && p.Data <= u.A }) {
		d.Calendario.Ultimo = nil
	}
	return nil
}

func (d *Dati) salvaPreferito(nome, da, a string) error {
	nome = pulisci(nome)
	if nome == "" {
		return errors.New("scrivi un nome per il menu preferito")
	}
	t0, err := leggiData(da)
	if err != nil {
		return err
	}
	if _, err := leggiData(a); err != nil {
		return err
	}
	if slices.ContainsFunc(d.Preferiti, func(p Preferito) bool { return p.Nome == nome }) {
		return errors.New("esiste già un menu preferito con questo nome")
	}
	pr := Preferito{ID: nuovoID(), Nome: nome, Pasti: []PastoPreferito{}}
	for _, p := range d.Calendario.Pasti {
		if p.Data < da || p.Data > a || d.ricetta(p.RicettaID) == nil {
			continue
		}
		t, err := leggiData(p.Data)
		if err != nil {
			return err
		}
		pr.Pasti = append(pr.Pasti, PastoPreferito{int(t.Sub(t0) / (24 * time.Hour)), p.Tipo, p.RicettaID, p.Persone})
	}
	if len(pr.Pasti) == 0 {
		return errors.New("in questo periodo non ci sono pasti da salvare")
	}
	d.Preferiti = append(d.Preferiti, pr)
	return nil
}

func (d *Dati) postiPreferito(id, inizio string) (*Preferito, []posto, error) {
	i := slices.IndexFunc(d.Preferiti, func(p Preferito) bool { return p.ID == id })
	if i < 0 {
		return nil, nil, errors.New("menu preferito non trovato")
	}
	p := &d.Preferiti[i]
	if len(p.Pasti) == 0 {
		return nil, nil, errors.New("le ricette di questo menu sono state eliminate")
	}
	t, err := leggiData(inizio)
	if err != nil {
		return nil, nil, err
	}
	var posti []posto
	for _, x := range p.Pasti {
		posti = append(posti, posto{x.Giorno, t.AddDate(0, 0, x.Giorno).Format(formatoData), x.Tipo})
	}
	return p, posti, nil
}

// applicaPreferito copia il menu a partire da inizio, senza toccare i pasti bloccati.
func (d *Dati) applicaPreferito(p *Preferito, posti []posto) error {
	da, a, messi := posti[0].data, posti[0].data, 0
	for i, s := range posti {
		da, a = min(da, s.data), max(a, s.data)
		if old := d.pasto(s.data, s.tipo); old != nil && old.Bloccato {
			continue
		}
		x := p.Pasti[i]
		d.mettiPasto(Pasto{Data: s.data, Tipo: s.tipo, RicettaID: x.RicettaID, Persone: x.Persone})
		messi++
	}
	if messi == 0 {
		return errors.New("tutti i pasti del periodo sono bloccati")
	}
	d.Calendario.Ultimo = &Intervallo{da, a}
	return nil
}
