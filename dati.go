package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	versioneDati = 1
	formatoData  = "2006-01-02"
	colazione    = "colazione"
	pranzo       = "pranzo"
	cena         = "cena"
	entrambi     = "entrambi" // pranzo e cena, non colazione
)

var (
	tipiPasto   = []string{colazione, pranzo, cena} // in ordine di giornata
	unitaValide = []string{"", "g", "kg", "ml", "l", "pz", "cucchiai", "q.b."}
	reColore    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

type Categoria struct {
	ID     string `json:"id"`
	Nome   string `json:"nome"`
	Colore string `json:"colore"`
}

type Ingrediente struct {
	Nome     string  `json:"nome"`
	Quantita float64 `json:"quantita,omitempty"` // 0 = non indicata
	Unita    string  `json:"unita,omitempty"`
}

type Ricetta struct {
	ID          string        `json:"id"`
	Nome        string        `json:"nome"`
	CategoriaID string        `json:"categoriaId,omitempty"`
	Porzioni    int           `json:"porzioni"`
	AdattaA     string        `json:"adattaA"`
	Ingredienti []Ingrediente `json:"ingredienti"`
	Note        string        `json:"note,omitempty"`
}

func (r Ricetta) adatta(tipo string) bool {
	return r.AdattaA == tipo || r.AdattaA == entrambi && tipo != colazione
}

type Pasto struct {
	Data      string `json:"data"`
	Tipo      string `json:"tipo"`
	RicettaID string `json:"ricettaId"`
	Persone   int    `json:"persone"`
	Bloccato  bool   `json:"bloccato,omitempty"`
	Nome      string `json:"nome,omitempty"` // solo se la ricetta è stata eliminata: serve allo storico
}

type PastoPreferito struct {
	Giorno    int    `json:"giorno"` // 0 = primo giorno
	Tipo      string `json:"tipo"`
	RicettaID string `json:"ricettaId"`
	Persone   int    `json:"persone"`
}

type Preferito struct {
	ID    string           `json:"id"`
	Nome  string           `json:"nome"`
	Pasti []PastoPreferito `json:"pasti"`
}

type Intervallo struct {
	Da string `json:"da"`
	A  string `json:"a"`
}

type Calendario struct {
	Pasti  []Pasto     `json:"pasti"`
	Ultimo *Intervallo `json:"ultimo,omitempty"` // ultimo menu generato
}

// Dati è tutto l'archivio. Ogni campo sta in un file separato, così una
// cartella sincronizzata trasferisce solo ciò che cambia.
type Dati struct {
	Categorie  []Categoria         `json:"categorie"`
	Ricette    []Ricetta           `json:"ricette"`
	Calendario Calendario          `json:"calendario"`
	Preferiti  []Preferito         `json:"preferiti"`
	Spunte     map[string][]string `json:"spunte"`   // "da|a" -> voci già prese
	Alimenti   map[string]float64  `json:"alimenti"` // "nome|unità" -> kcal scritte dall'utente
}

type busta struct {
	Versione int             `json:"versione"`
	Dati     json.RawMessage `json:"dati"`
}

const (
	fCategorie  = "categorie.json"
	fRicette    = "ricette.json"
	fCalendario = "calendario.json"
	fPreferiti  = "preferiti.json"
	fSpunte     = "spesa.json"
	fAlimenti   = "alimenti.json"
)

var tuttiIFile = []string{fCategorie, fRicette, fCalendario, fPreferiti, fSpunte, fAlimenti}

func (d *Dati) campo(file string) any {
	switch file {
	case fCategorie:
		return &d.Categorie
	case fRicette:
		return &d.Ricette
	case fCalendario:
		return &d.Calendario
	case fPreferiti:
		return &d.Preferiti
	case fAlimenti:
		return &d.Alimenti
	}
	return &d.Spunte
}

func categorieIniziali() []Categoria {
	return []Categoria{{nuovoID(), "Carne", "#d64545"}, {nuovoID(), "Pesce", "#3d82c3"},
		{nuovoID(), "Pasta e riso", "#f0a52b"}, {nuovoID(), "Verdure", "#43a35c"}, {nuovoID(), "Uova e formaggi", "#9a5fc0"}}
}

// carica legge l'archivio. Un file assente equivale a vuoto; uno illeggibile è
// un errore, così nessun comando può riscriverlo.
func carica(dir string) (*Dati, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("cartella dati non raggiungibile: %s", dir)
	}
	d := &Dati{}
	for _, f := range tuttiIFile {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if errors.Is(err, fs.ErrNotExist) {
			if f == fCategorie {
				d.Categorie = categorieIniziali()
				if err := d.salva(dir, fCategorie); err != nil {
					return nil, err
				}
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("impossibile leggere %s: %w", f, err)
		}
		var e busta
		if err := json.Unmarshal(b, &e); err != nil {
			return nil, fmt.Errorf("il file %s è danneggiato e non verrà modificato (la copia precedente è %s.bak): %w", f, f, err)
		}
		if e.Versione != versioneDati {
			return nil, fmt.Errorf("il file %s ha una versione non supportata (%d)", f, e.Versione)
		}
		if err := json.Unmarshal(e.Dati, d.campo(f)); err != nil {
			return nil, fmt.Errorf("il file %s è danneggiato e non verrà modificato (la copia precedente è %s.bak): %w", f, f, err)
		}
	}
	if d.Spunte == nil {
		d.Spunte = map[string][]string{}
	}
	if d.Alimenti == nil {
		d.Alimenti = map[string]float64{}
	}
	return d, nil
}

func (d *Dati) salva(dir string, files ...string) error {
	for _, f := range files {
		raw, err := json.Marshal(d.campo(f))
		if err != nil {
			return err
		}
		b, err := json.MarshalIndent(busta{versioneDati, raw}, "", "  ")
		if err != nil {
			return err
		}
		if err := scrivi(filepath.Join(dir, f), b); err != nil {
			return fmt.Errorf("salvataggio di %s non riuscito: %w", f, err)
		}
	}
	return nil
}

// scrivi sostituisce il file in modo atomico e tiene la versione precedente in .bak.
func scrivi(path string, b []byte) error {
	t, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(b)
	if err == nil {
		err = t.Sync()
	}
	if e := t.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", old, 0o600); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Su Windows antivirus e sincronizzazione possono tenere aperto il file per
	// un attimo: si riprova per circa un secondo prima di arrendersi.
	for n := 0; ; n++ {
		if err = os.Rename(t.Name(), path); err == nil || n == 20 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func contieneArchivio(dir string) bool {
	return slices.ContainsFunc(tuttiIFile, func(f string) bool {
		_, err := os.Stat(filepath.Join(dir, f))
		return err == nil
	})
}

func nuovoID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func pulisci(s string) string { return strings.Join(strings.Fields(s), " ") }

func leggiData(s string) (time.Time, error) {
	t, err := time.Parse(formatoData, s)
	if err != nil {
		return t, errors.New("data non valida: " + s)
	}
	return t, nil
}

func controllaPersone(n int) error {
	if n < 1 || n > 50 {
		return errors.New("persone: da 1 a 50")
	}
	return nil
}

func (d *Dati) ricetta(id string) *Ricetta {
	if i := slices.IndexFunc(d.Ricette, func(r Ricetta) bool { return r.ID == id }); i >= 0 {
		return &d.Ricette[i]
	}
	return nil
}

func (d *Dati) pasto(data, tipo string) *Pasto {
	if i := slices.IndexFunc(d.Calendario.Pasti, func(p Pasto) bool { return p.Data == data && p.Tipo == tipo }); i >= 0 {
		return &d.Calendario.Pasti[i]
	}
	return nil
}

func (d *Dati) togliPasto(data, tipo string) {
	d.Calendario.Pasti = slices.DeleteFunc(d.Calendario.Pasti, func(p Pasto) bool { return p.Data == data && p.Tipo == tipo })
}

func (d *Dati) mettiPasto(p Pasto) {
	d.togliPasto(p.Data, p.Tipo)
	d.Calendario.Pasti = append(d.Calendario.Pasti, p)
	slices.SortFunc(d.Calendario.Pasti, func(a, b Pasto) int {
		if c := strings.Compare(a.Data, b.Data); c != 0 {
			return c
		}
		return slices.Index(tipiPasto, a.Tipo) - slices.Index(tipiPasto, b.Tipo)
	})
}

func (d *Dati) salvaCategoria(c Categoria) error {
	c.Nome = pulisci(c.Nome)
	if c.Nome == "" {
		return errors.New("scrivi il nome della categoria")
	}
	if !reColore.MatchString(c.Colore) {
		return errors.New("colore non valido")
	}
	for _, x := range d.Categorie {
		if x.ID != c.ID && strings.EqualFold(x.Nome, c.Nome) {
			return errors.New("esiste già una categoria con questo nome")
		}
	}
	if c.ID == "" {
		c.ID = nuovoID()
		d.Categorie = append(d.Categorie, c)
		return nil
	}
	for i := range d.Categorie {
		if d.Categorie[i].ID == c.ID {
			d.Categorie[i] = c
			return nil
		}
	}
	return errors.New("categoria non trovata")
}

func (d *Dati) eliminaCategoria(id string) {
	d.Categorie = slices.DeleteFunc(d.Categorie, func(c Categoria) bool { return c.ID == id })
	for i := range d.Ricette {
		if d.Ricette[i].CategoriaID == id {
			d.Ricette[i].CategoriaID = ""
		}
	}
}

func (d *Dati) salvaRicetta(r Ricetta) error {
	r.Nome = pulisci(r.Nome)
	if r.Nome == "" {
		return errors.New("scrivi il nome della ricetta")
	}
	if r.Porzioni < 1 || r.Porzioni > 50 {
		return errors.New("porzioni: da 1 a 50")
	}
	if r.AdattaA != entrambi && !slices.Contains(tipiPasto, r.AdattaA) {
		return errors.New("indica se la ricetta è adatta a colazione, pranzo, cena o pranzo e cena")
	}
	if r.CategoriaID != "" && !slices.ContainsFunc(d.Categorie, func(c Categoria) bool { return c.ID == r.CategoriaID }) {
		return errors.New("categoria non trovata")
	}
	ing := []Ingrediente{}
	for _, i := range r.Ingredienti {
		i.Nome = pulisci(i.Nome)
		if i.Nome == "" {
			if i.Quantita != 0 {
				return errors.New("c'è una quantità senza il nome dell'ingrediente")
			}
			continue
		}
		if i.Quantita < 0 || i.Quantita > 1e6 {
			return errors.New("quantità non valida per " + i.Nome)
		}
		if !slices.Contains(unitaValide, i.Unita) {
			return errors.New("unità non valida per " + i.Nome)
		}
		if i.Unita == "q.b." {
			i.Quantita = 0
		}
		ing = append(ing, i)
	}
	r.Ingredienti = ing
	for _, x := range d.Ricette {
		if x.ID != r.ID && strings.EqualFold(x.Nome, r.Nome) {
			return errors.New("esiste già una ricetta con questo nome")
		}
	}
	if r.ID == "" {
		r.ID = nuovoID()
		d.Ricette = append(d.Ricette, r)
		return nil
	}
	old := d.ricetta(r.ID)
	if old == nil {
		return errors.New("ricetta non trovata")
	}
	*old = r
	return nil
}

// eliminaRicetta svuota i pasti da oggi in poi; quelli passati restano nello
// storico con il nome che la ricetta aveva.
func (d *Dati) eliminaRicetta(id, oggi string) {
	r := d.ricetta(id)
	if r == nil {
		return
	}
	nome := r.Nome
	d.Calendario.Pasti = slices.DeleteFunc(d.Calendario.Pasti, func(p Pasto) bool { return p.RicettaID == id && p.Data >= oggi })
	for i := range d.Calendario.Pasti {
		if d.Calendario.Pasti[i].RicettaID == id {
			d.Calendario.Pasti[i].Nome = nome
		}
	}
	for i := range d.Preferiti {
		d.Preferiti[i].Pasti = slices.DeleteFunc(d.Preferiti[i].Pasti, func(p PastoPreferito) bool { return p.RicettaID == id })
	}
	d.Ricette = slices.DeleteFunc(d.Ricette, func(r Ricetta) bool { return r.ID == id })
}
