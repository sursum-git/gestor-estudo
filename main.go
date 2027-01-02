package main

import (
	"crypto/sha256"

	"database/sql"
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	_ "github.com/mattn/go-sqlite3"
)

//go:embed page.html
var markup string

//go:embed style.css
var css string

//go:embed agenda.js
var agendaJS []byte

//go:embed curso.js
var courseJS []byte

//go:embed menu.js
var menuJS []byte

//go:embed interface.js
var interfaceJS []byte

//go:embed avisos-estudo.js
var studyAlertsJS []byte

//go:embed bncc-busca.js
var bnccSearchJS []byte

type app struct {
	scheduleMu  sync.Mutex
	alertsMu    sync.Mutex
	referenceMu sync.Mutex
	db          *sql.DB
	password    [32]byte
	mu          sync.Mutex
	sessions    map[string]session
	limits      map[int]throttle
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--gerar-chaves-push" {
		private, public, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			log.Fatal("Não foi possível gerar as chaves de push.")
		}
		fmt.Printf("GESTOR_PUSH_PUBLICA=%s\nGESTOR_PUSH_PRIVADA=%s\n", public, private)
		return
	}
	secret := os.Getenv("GESTOR_SENHA")
	if len(secret) < 12 {
		log.Fatal("Defina GESTOR_SENHA com pelo menos 12 caracteres.")
	}
	if err := os.MkdirAll("data", 0700); err != nil {
		log.Fatal(err)
	}
	a, err := openApp("data/gestor.db", secret)
	if err != nil {
		log.Fatal(err)
	}
	defer a.db.Close()
	a.startStudyAlertWorker()
	addr := os.Getenv("GESTOR_ADDR")
	if addr == "" {
		addr = "127.0.0.1:3000"
	}
	log.Print("Gestor de Estudos em ", addr)
	server := http.Server{Addr: addr, Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
func openApp(path, password string) (*app, error) {
	db, err := sql.Open("sqlite3", path+"?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema + accessSchema); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateCourses(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateDays(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateSharedAgenda(db); err != nil {
		db.Close()
		return nil, err
	}
	if _, err = db.Exec(comunicadosSchema + planningSchema + alertsSchema + acompanhamentoSchema + pushSchema + integrationSchema + calendarSchema); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateIntegration(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateIntegrationScopes(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateCatalogoMaterias(db); err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateReferenceDate(db); err != nil {
		db.Close()
		return nil, err
	}
	var alertActive bool
	if err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('estudo_avisos') WHERE name='ativo')`).Scan(&alertActive); err != nil {
		db.Close()
		return nil, err
	}
	if !alertActive {
		if _, err = db.Exec(`ALTER TABLE estudo_avisos ADD COLUMN ativo INTEGER NOT NULL DEFAULT 1`); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &app{db: db, password: sha256.Sum256([]byte(password)), sessions: map[string]session{}, limits: map[int]throttle{}}, nil
}

//go:embed access.html
var accessMarkup string

//go:embed shared.html
var sharedMarkup string

var page = template.Must(template.New("page").Parse(markup + accessMarkup + sharedMarkup))

func render(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, data); err != nil {
		log.Print(err)
	}
}
func (a *app) routes() http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != "GET" && r.Method != "POST" {
			http.Error(w, "Método inválido", 405)
			return
		}
		if r.URL.Path == "/avisos-estudo.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(studyAlertsJS)
			return
		}
		if r.URL.Path == "/interface.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(interfaceJS)
			return
		}
		if r.URL.Path == "/bncc-busca.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(bnccSearchJS)
			return
		}
		if r.URL.Path == "/push-worker.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(pushWorkerJS)
			return
		}
		if r.URL.Path == "/menu.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(menuJS)
			return
		}
		if r.URL.Path == "/agenda.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(agendaJS)
			return
		}
		if r.URL.Path == "/curso.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Write(courseJS)
			return
		}
		if r.URL.Path == "/style.css" {
			w.Header().Set("Content-Type", "text/css")
			w.Write([]byte(css))
			return
		}
		if r.URL.Path == "/api/agenda" || r.URL.Path == "/api/contexto" {
			a.agendaAPI(w, r)
			return
		}
		if r.URL.Path == "/api/periodos" || r.URL.Path == "/api/periodos/contexto" {
			a.periodsAPI(w, r)
			return
		}
		if r.Method == "POST" && r.URL.Path != "/foto" && r.URL.Path != "/comunicado-imagem" {
			r.Body = http.MaxBytesReader(w, r.Body, 32768)
			if r.ParseForm() != nil {
				http.Error(w, "Formulário inválido", 400)
				return
			}
		}
		if r.URL.Path == "/login" {
			a.login(w, r)
			return
		}
		if r.URL.Path == "/cadastro" {
			a.register(w, r)
			return
		}
		user, ok := a.current(r)
		if !ok {
			destino := "/login"
			if r.Method == "GET" && r.URL.Path == "/tarefa" {
				if retorno := safeTaskReturn(r.URL.RequestURI()); retorno != "" {
					destino += "?retorno=" + url.QueryEscape(retorno)
				}
			}
			http.Redirect(w, r, destino, 303)
			return
		}
		if r.URL.Path == "/tarefa" {
			a.taskDetail(w, r, user)
			return
		}
		if r.URL.Path == "/minha-senha" {
			a.ownPassword(w, r, user)
			return
		}
		if r.URL.Path == "/integracoes" {
			a.integrations(w, r, user)
			return
		}
		if r.URL.Path == "/data-referencia" {
			a.referenceDatePage(w, r, user)
			return
		}
		if r.URL.Path == "/calendario" {
			a.calendar(w, r, user)
			return
		}
		if r.URL.Path == "/sair" && r.Method == "POST" {
			a.mu.Lock()
			cookie, _ := r.Cookie("sessao")
			delete(a.sessions, cookie.Value)
			a.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "sessao", Path: "/", MaxAge: -1, HttpOnly: true})
			http.Redirect(w, r, "/login", 303)
			return
		}
		if r.URL.Path == "/avisos-estudo" {
			a.studyAlerts(w, r, user)
			return
		}
		if r.URL.Path == "/push" {
			a.pushEndpoint(w, r, user)
			return
		}
		if r.URL.Path == "/bncc" {
			a.bncc(w, r, user)
			return
		}
		if r.URL.Path == "/bncc-sugestoes" {
			a.bnccSuggestions(w, r, user)
			return
		}
		if r.URL.Path == "/planejamento" {
			a.planning(w, r, user)
			return
		}
		if (r.URL.Path == "/" && (user.ID == 0 || user.Role == "Responsável")) || r.URL.Path == "/acompanhamento" || r.URL.Path == "/cadastros" {
			a.acompanhamento(w, r, user)
			return
		}
		if r.URL.Path == "/compartilhado" {
			a.sharedAgenda(w, r, user)
			return
		}
		if r.URL.Path == "/comunicados" || r.URL.Path == "/comunicado-imagem" {
			a.notices(w, r, user)
			return
		}
		if user.ID != 0 {
			a.reader(w, r, user)
			return
		}
		if r.URL.Path == "/usuarios" {
			a.accounts(w, r, user)
			return
		}
		if r.URL.Path == "/foto" {
			a.photos(w, r, user)
			return
		}
		a.manage(w, r, user)
	}))
}
