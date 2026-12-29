package main

import (
	_ "embed"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

//go:embed alimenti.tsv
var alimentiTSV string

type alimento struct {
	nome      string
	parole    []string
	kcal      float64 // per 100 g
	pezzo     float64 // grammi, 0 = non noto
	cucchiaio float64 // grammi, 0 = non noto
}

var alimenti = leggiAlimenti(alimentiTSV)

func leggiAlimenti(tsv string) (out []alimento) {
	for riga := range strings.Lines(tsv) {
		riga = strings.TrimRight(riga, "\r\n")
		if riga == "" || riga[0] == '#' {
			continue
		}
		c := strings.Split(riga, "\t")
		var v [3]float64
		for i := range v {
			if c[i+1] != "" {
				n, err := strconv.ParseFloat(c[i+1], 64)
				if err != nil {
					panic("alimenti.tsv: " + riga)
				}
				v[i] = n
			}
		}
		for n := range strings.SplitSeq(c[0], "|") {
			out = append(out, alimento{n, parole(n), v[0], v[1], v[2]})
		}
	}
	return out
}

// parole divide un nome in parole minuscole, senza accenti né preposizioni.
func parole(s string) []string {
	s = strings.NewReplacer("à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u", "ü", "u").Replace(strings.ToLower(s))
	p := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return slices.DeleteFunc(p, func(w string) bool {
		return slices.Contains([]string{"di", "d", "da", "al", "all", "alla", "ai", "e", "in", "con", "per"}, w)
	})
}

// cercaAlimento trova la voce con più parole tutte presenti nel nome; a parità
// vince quella che compare prima ("olio di semi" è olio).
func cercaAlimento(nome string) *alimento {
	p := parole(nome)
	var best *alimento
	bestPos := 0
	for i := range alimenti {
		a := &alimenti[i]
		pos := len(p)
		tutte := true
		for _, w := range a.parole {
			j := slices.Index(p, w)
			if j < 0 {
				tutte = false
				break
			}
			pos = min(pos, j)
		}
		if tutte && (best == nil || len(a.parole) > len(best.parole) || len(a.parole) == len(best.parole) && pos < bestPos) {
			best, bestPos = a, pos
		}
	}
	return best
}

// unitaKcal dice a cosa si riferisce il valore: 100 g, 100 ml, un pezzo o un cucchiaio.
func unitaKcal(u string) (chiave, per string, divisore float64) {
	switch u {
	case "g":
		return "g", "100 g", 100
	case "kg":
		return "g", "100 g", 0.1
	case "ml":
		return "ml", "100 ml", 100
	case "l":
		return "ml", "100 ml", 0.1
	case "cucchiai":
		return "cucchiai", "cucchiaio", 1
	case "q.b.":
		return "", "", 0
	}
	return "pz", "pezzo", 1
}

// automatico è il valore di tabella nell'unità richiesta, se si può ricavare.
func (a *alimento) automatico(chiave string) (float64, bool) {
	switch {
	case a.kcal == 0:
		return 0, true
	case chiave == "g":
		return a.kcal, true
	case chiave == "ml" && a.cucchiaio > 0:
		return a.kcal * a.cucchiaio / 15, true // un cucchiaio = 15 ml
	case chiave == "ml":
		return a.kcal, true
	case chiave == "pz" && a.pezzo > 0:
		return a.kcal * a.pezzo / 100, true
	case chiave == "cucchiai" && a.cucchiaio > 0:
		return a.kcal * a.cucchiaio / 100, true
	}
	return 0, false
}

func chiaveKcal(nome, unita string) string { return strings.ToLower(pulisci(nome)) + "|" + unita }

type RigaKcal struct {
	Ingrediente
	Modificato bool     `json:"modificato"` // il valore è stato scritto a mano adesso
	Valore     *float64 `json:"valore"`     // nil = torna a quello automatico
}

type EsitoKcal struct {
	Per        string   `json:"per"`        // "100 g", "pezzo"...; vuoto per q.b.
	Automatico *float64 `json:"automatico"` // dalla tabella
	Mio        *float64 `json:"mio"`        // salvato dall'utente
	Come       string   `json:"come"`       // voce di tabella usata
	Kcal       *float64 `json:"kcal"`       // nil = non calcolabile
}

type Energia struct {
	Totale   float64 `json:"totale"`
	Parziale bool    `json:"parziale"` // qualche ingrediente non è nel conto
}

func (d *Dati) energia(righe []RigaKcal) ([]EsitoKcal, Energia) {
	out, tot := make([]EsitoKcal, len(righe)), Energia{}
	for i, r := range righe {
		if pulisci(r.Nome) == "" {
			continue
		}
		e := &out[i]
		chiave, per, div := unitaKcal(r.Unita)
		e.Per = per
		a := cercaAlimento(r.Nome)
		if a != nil {
			e.Come = a.nome
			if v, ok := a.automatico(chiave); ok && chiave != "" {
				e.Automatico = &v
			}
		}
		if v, ok := d.Alimenti[chiaveKcal(r.Nome, chiave)]; ok {
			e.Mio = &v
		}
		valore := e.Automatico
		if r.Modificato && r.Valore != nil {
			valore = r.Valore
		} else if !r.Modificato && e.Mio != nil {
			valore = e.Mio
		}
		switch {
		case a != nil && a.kcal == 0 && (valore == nil || *valore == 0), valore != nil && *valore == 0:
			e.Kcal = new(float64) // trascurabile, anche senza quantità
		case valore != nil && r.Quantita > 0:
			k := *valore * r.Quantita / div
			e.Kcal = &k
			tot.Totale += k
		default:
			tot.Parziale = true
		}
	}
	return out, tot
}

// energiaRicette calcola le kcal per porzione di ogni ricetta con ingredienti.
func (d *Dati) energiaRicette() map[string]Energia {
	out := map[string]Energia{}
	for _, r := range d.Ricette {
		if len(r.Ingredienti) == 0 {
			continue
		}
		righe := make([]RigaKcal, len(r.Ingredienti))
		for i, x := range r.Ingredienti {
			righe[i].Ingrediente = x
		}
		_, e := d.energia(righe)
		e.Totale /= float64(max(r.Porzioni, 1))
		out[r.ID] = e
	}
	return out
}

// salvaKcal ricorda i valori scritti a mano: valgono per tutte le ricette.
func (d *Dati) salvaKcal(righe []RigaKcal) error {
	for _, r := range righe {
		chiave, _, _ := unitaKcal(r.Unita)
		if !r.Modificato || chiave == "" || pulisci(r.Nome) == "" {
			continue
		}
		k := chiaveKcal(r.Nome, chiave)
		if r.Valore == nil {
			delete(d.Alimenti, k)
			continue
		}
		if *r.Valore < 0 || *r.Valore > 5000 {
			return errors.New("kcal non valide per " + pulisci(r.Nome))
		}
		d.Alimenti[k] = *r.Valore
	}
	return nil
}
