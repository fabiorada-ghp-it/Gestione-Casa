package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	webview "github.com/jchv/go-webview2"
	"github.com/ncruces/zenity"
)

const titolo = "Gestione Casa"

//go:embed ui/index.html
var indexHTML string

// Config resta sul PC; i dati stanno nella cartella scelta.
type Config struct {
	Cartella string `json:"cartella"` // vuota = predefinita
	Tema     string `json:"tema"`     // "light", "dark" o vuoto: come Windows
	Persone  int    `json:"persone"`
	Porzioni int    `json:"porzioni"`
}

func (c Config) valida() error {
	if c.Tema != "" && c.Tema != "light" && c.Tema != "dark" {
		return errors.New("tema non valido")
	}
	if c.Porzioni < 1 || c.Porzioni > 50 {
		return errors.New("porzioni: da 1 a 50")
	}
	return controllaPersone(c.Persone)
}

type App struct {
	mu          sync.Mutex
	cfg         Config
	cfgPath     string
	predefinita string
	adesso      func() time.Time
	rnd         *rand.Rand
	scegli      func(da string) (string, error)
}

func nuovaApp(cfgPath, predefinita string) (*App, error) {
	a := &App{cfgPath: cfgPath, predefinita: predefinita, adesso: time.Now,
		rnd: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), cfg: Config{Persone: 2, Porzioni: 2}}
	a.scegli = func(da string) (string, error) {
		return zenity.SelectFile(zenity.Title("Scegli la cartella dei dati"), zenity.Directory(), zenity.Filename(da+string(filepath.Separator)))
	}
	b, err := os.ReadFile(cfgPath)
	if err == nil {
		if err = json.Unmarshal(b, &a.cfg); err == nil {
			err = a.cfg.valida()
		}
		if err != nil {
			return nil, fmt.Errorf("configurazione non valida (%s): %w", cfgPath, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if a.cfg.Cartella == "" {
		if err := os.MkdirAll(predefinita, 0o700); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (a *App) dir() string {
	if a.cfg.Cartella != "" {
		return a.cfg.Cartella
	}
	return a.predefinita
}

func (a *App) oggi() string { return a.adesso().Format(formatoData) }

func (a *App) salvaConfig(c Config) error {
	if err := c.valida(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.cfgPath), 0o700); err != nil {
		return err
	}
	if err := scrivi(a.cfgPath, b); err != nil {
		return err
	}
	a.cfg = c
	return nil
}

type Stato struct {
	*Dati
	Config   Config             `json:"config"`
	Cartella string             `json:"cartella"`
	Oggi     string             `json:"oggi"`
	Energia  map[string]Energia `json:"energia"` // kcal per porzione di ogni ricetta
	Errore   string             `json:"errore"`  // archivio non leggibile: si possono solo cambiare i parametri
}

func (a *App) stato() Stato {
	d, err := carica(a.dir())
	s := Stato{Dati: d, Config: a.cfg, Cartella: a.dir(), Oggi: a.oggi()}
	if err != nil {
		s.Dati, s.Errore = &Dati{}, err.Error()
	}
	s.Energia = s.energiaRicette()
	return s
}

type conferma struct {
	DaConfermare int `json:"daConfermare"`
}

// handle esegue un comando dell'interfaccia. I dati vengono riletti ogni volta,
// così si vedono le modifiche arrivate da una cartella sincronizzata.
func (a *App) handle(cmd string, arg json.RawMessage) (any, error) {
	if cmd == "param.cartella" {
		return a.cambiaCartella()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch cmd {
	case "stato":
		return a.stato(), nil
	case "param.salva":
		c := a.cfg
		if err := json.Unmarshal(arg, &c); err != nil {
			return nil, err
		}
		c.Cartella = a.cfg.Cartella
		if err := a.salvaConfig(c); err != nil {
			return nil, err
		}
		return a.stato(), nil
	}

	d, err := carica(a.dir())
	if err != nil {
		return nil, err
	}
	var in struct {
		ID, Nome, Data, Tipo, RicettaID, Inizio, Da, A, Chiave string
		Giorni, Persone                                        int
		Bloccato, Conferma, Preso                              bool
	}
	var file []string
	switch cmd {
	case "categoria.salva":
		var c Categoria
		if err := json.Unmarshal(arg, &c); err != nil {
			return nil, err
		}
		if err := d.salvaCategoria(c); err != nil {
			return nil, err
		}
		file = []string{fCategorie}
	case "ricetta.salva":
		var r Ricetta
		if err := json.Unmarshal(arg, &r); err != nil {
			return nil, err
		}
		var k struct{ Kcal []RigaKcal }
		if err := json.Unmarshal(arg, &k); err != nil {
			return nil, err
		}
		if err := d.salvaRicetta(r); err != nil {
			return nil, err
		}
		if err := d.salvaKcal(k.Kcal); err != nil {
			return nil, err
		}
		file = []string{fRicette}
		if slices.ContainsFunc(k.Kcal, func(r RigaKcal) bool { return r.Modificato }) {
			file = append(file, fAlimenti)
		}
	case "kcal":
		var righe []RigaKcal
		if err := json.Unmarshal(arg, &righe); err != nil {
			return nil, err
		}
		esiti, tot := d.energia(righe)
		return struct {
			Righe []EsitoKcal `json:"righe"`
			Energia
		}{esiti, tot}, nil
	default:
		if err := json.Unmarshal(arg, &in); err != nil {
			return nil, err
		}
	}
	switch cmd {
	case "categoria.salva", "ricetta.salva":
	case "categoria.elimina":
		d.eliminaCategoria(in.ID)
		file = []string{fRicette, fCategorie}
	case "ricetta.elimina":
		d.eliminaRicetta(in.ID, a.oggi())
		file = []string{fCalendario, fPreferiti, fRicette}
	case "pasto.salva":
		if _, err := leggiData(in.Data); err != nil {
			return nil, err
		}
		if !slices.Contains(tipiPasto, in.Tipo) {
			return nil, errors.New("pasto non valido")
		}
		if in.RicettaID == "" {
			d.togliPasto(in.Data, in.Tipo)
		} else {
			if d.ricetta(in.RicettaID) == nil {
				return nil, errors.New("ricetta non trovata")
			}
			if err := controllaPersone(in.Persone); err != nil {
				return nil, err
			}
			d.mettiPasto(Pasto{Data: in.Data, Tipo: in.Tipo, RicettaID: in.RicettaID, Persone: in.Persone, Bloccato: in.Bloccato})
		}
		file = []string{fCalendario}
	case "menu.genera":
		posti, err := d.postiMenu(in.Inizio, in.Giorni)
		if err != nil {
			return nil, err
		}
		if n := d.daSostituire(posti); n > 0 && !in.Conferma {
			return conferma{n}, nil
		}
		if err := d.genera(in.Inizio, in.Giorni, in.Persone, a.rnd); err != nil {
			return nil, err
		}
		file = []string{fCalendario}
	case "menu.elimina":
		if err := d.eliminaMenu(in.Da, in.A); err != nil {
			return nil, err
		}
		file = []string{fCalendario}
	case "preferito.salva":
		if err := d.salvaPreferito(in.Nome, in.Da, in.A); err != nil {
			return nil, err
		}
		file = []string{fPreferiti}
	case "preferito.elimina":
		d.Preferiti = slices.DeleteFunc(d.Preferiti, func(p Preferito) bool { return p.ID == in.ID })
		file = []string{fPreferiti}
	case "preferito.applica":
		p, posti, err := d.postiPreferito(in.ID, in.Inizio)
		if err != nil {
			return nil, err
		}
		if n := d.daSostituire(posti); n > 0 && !in.Conferma {
			return conferma{n}, nil
		}
		if err := d.applicaPreferito(p, posti); err != nil {
			return nil, err
		}
		file = []string{fCalendario}
	case "spesa":
		return d.spesa(in.Da, in.A)
	case "spesa.spunta":
		d.spunta(in.Da, in.A, in.Chiave, in.Preso)
		if err := d.salva(a.dir(), fSpunte); err != nil {
			return nil, err
		}
		return d.spesa(in.Da, in.A)
	default:
		return nil, errors.New("comando sconosciuto: " + cmd)
	}
	if err := d.salva(a.dir(), file...); err != nil {
		return nil, err
	}
	return a.stato(), nil
}

// cambiaCartella usa l'archivio presente nella nuova cartella; se non c'è,
// vi copia quello attuale. La cartella precedente non viene toccata.
func (a *App) cambiaCartella() (any, error) {
	a.mu.Lock()
	attuale := a.dir()
	a.mu.Unlock()
	nuova, err := a.scegli(attuale)
	a.mu.Lock()
	defer a.mu.Unlock()
	if errors.Is(err, zenity.ErrCanceled) {
		return a.stato(), nil
	}
	if err != nil {
		return nil, err
	}
	if !contieneArchivio(nuova) {
		d, err := carica(attuale)
		if err != nil {
			return nil, err
		}
		if err := d.salva(nuova, tuttiIFile...); err != nil {
			return nil, err
		}
	}
	if _, err := carica(nuova); err != nil {
		return nil, err
	}
	c := a.cfg
	c.Cartella = nuova
	if err := a.salvaConfig(c); err != nil {
		return nil, err
	}
	return a.stato(), nil
}

// cartellaPredefinita è "dati" accanto all'eseguibile, se esiste (programma
// portatile), altrimenti una cartella nel profilo dell'utente.
func cartellaPredefinita(exe, home string) string {
	d := filepath.Join(filepath.Dir(exe), "dati")
	if st, err := os.Stat(d); err == nil && st.IsDir() {
		return d
	}
	return filepath.Join(home, "Gestione-Casa-Dati")
}

func fatal(err error) {
	_ = zenity.Error(err.Error(), zenity.Title(titolo))
	os.Exit(1)
}

func (a *App) pagina() string { return strings.ReplaceAll(indexHTML, "{{THEME}}", a.cfg.Tema) }

// finestra crea la finestra e la collega ai comandi; nil se manca WebView2.
func finestra(a *App, dataPath string) webview.WebView {
	w := webview.NewWithOptions(webview.WebViewOptions{AutoFocus: true,
		DataPath:      dataPath,
		WindowOptions: webview.WindowOptions{Title: titolo, Width: 1360, Height: 880, Center: true}})
	if w == nil {
		return nil
	}
	// I comandi girano in goroutine e rispondono con __reply, così la finestra
	// non si blocca.
	_ = w.Bind("__send", func(id int, cmd, arg string) {
		go func() {
			v, err := a.handle(cmd, json.RawMessage(arg))
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			b, e := json.Marshal([]any{id, v, msg})
			if e != nil {
				b, _ = json.Marshal([]any{id, nil, e.Error()})
			}
			w.Dispatch(func() { w.Eval("__reply(" + string(b) + ")") })
		}()
	})
	return w
}

func main() {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	a, err := nuovaApp(filepath.Join(cfgDir, "gestione-casa", "config.json"), cartellaPredefinita(exe, home))
	if err != nil {
		fatal(err)
	}
	w := finestra(a, filepath.Join(cache, "gestione-casa", "webview"))
	if w == nil {
		fatal(errors.New("serve Microsoft Edge WebView2 Runtime"))
	}
	defer w.Destroy()
	w.SetHtml(a.pagina())
	w.Run()
}
