package main

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

type VoceSpesa struct {
	Chiave   string   `json:"chiave"`
	Nome     string   `json:"nome"`
	Quantita string   `json:"quantita"` // già formattata, es. "1,2 kg"
	Ricette  []string `json:"ricette"`
	Preso    bool     `json:"preso"`
	valore   float64
	unita    string
}

type Spesa struct {
	Voci     []*VoceSpesa `json:"voci"`
	Pasti    int          `json:"pasti"`
	Mancanti []string     `json:"mancanti"` // ricette eliminate: ingredienti non più noti
}

func (d *Dati) spesa(da, a string) (*Spesa, error) {
	if _, err := leggiData(da); err != nil {
		return nil, err
	}
	if _, err := leggiData(a); err != nil {
		return nil, err
	}
	if da > a {
		return nil, errors.New("la data finale viene prima di quella iniziale")
	}
	out := &Spesa{Voci: []*VoceSpesa{}, Mancanti: []string{}}
	voci := map[string]*VoceSpesa{}
	for _, p := range d.Calendario.Pasti {
		if p.Data < da || p.Data > a {
			continue
		}
		out.Pasti++
		r := d.ricetta(p.RicettaID)
		if r == nil {
			if !slices.Contains(out.Mancanti, p.Nome) {
				out.Mancanti = append(out.Mancanti, p.Nome)
			}
			continue
		}
		for _, i := range r.Ingredienti {
			q, u := base(i.Quantita, i.Unita)
			k := strings.ToLower(pulisci(i.Nome)) + "|" + u
			v := voci[k]
			if v == nil {
				v = &VoceSpesa{Chiave: k, Nome: i.Nome, unita: u, Preso: slices.Contains(d.Spunte[da+"|"+a], k)}
				voci[k] = v
				out.Voci = append(out.Voci, v)
			}
			v.valore += q * float64(p.Persone) / float64(max(r.Porzioni, 1))
			if !slices.Contains(v.Ricette, r.Nome) {
				v.Ricette = append(v.Ricette, r.Nome)
			}
		}
	}
	for _, v := range out.Voci {
		v.Quantita = formatta(v.valore, v.unita)
	}
	slices.SortFunc(out.Voci, func(a, b *VoceSpesa) int { return strings.Compare(a.Chiave, b.Chiave) })
	return out, nil
}

// base riporta alle unità sommabili. "nessuna" = ingrediente senza quantità.
func base(q float64, u string) (float64, string) {
	switch {
	case q == 0 || u == "q.b.":
		return 0, "nessuna"
	case u == "kg":
		return q * 1000, "g"
	case u == "l":
		return q * 1000, "ml"
	case u == "":
		return q, "pz"
	}
	return q, u
}

func formatta(v float64, u string) string {
	switch {
	case u == "nessuna":
		return ""
	case u == "g" && v >= 1000:
		v, u = v/1000, "kg"
	case u == "ml" && v >= 1000:
		v, u = v/1000, "l"
	case u == "pz":
		v = math.Ceil(v - 1e-9) // non si compra mezzo pezzo
	case u == "g" || u == "ml":
		v = max(math.Round(v), 1)
	}
	return strings.Replace(strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64), ".", ",", 1) + " " + u
}

func (d *Dati) spunta(da, a, chiave string, preso bool) {
	k := da + "|" + a
	l := slices.DeleteFunc(slices.Clone(d.Spunte[k]), func(s string) bool { return s == chiave })
	if preso {
		l = append(l, chiave)
	}
	if len(l) == 0 {
		delete(d.Spunte, k)
		return
	}
	d.Spunte[k] = l
}
