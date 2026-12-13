package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"html/template"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed page.html
var markup string

//go:embed style.css
var css string

type app struct {
	db       *sql.DB
	password [32]byte
	mu       sync.Mutex
	sessions map[string]time.Time
	failures int
	retry    time.Time
}

func main() {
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
	addr := os.Getenv("GESTOR_ADDR")
	if addr == "" {
		addr = "127.0.0.1:3000"
	}
	log.Print("Gestor de Estudos em ", addr)
	server := http.Server{Addr: addr, Handler: a.routes(), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
func openApp(path, password string) (*app, error) {
	db, err := sql.Open("sqlite3", path+"?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &app{db: db, password: sha256.Sum256([]byte(password)), sessions: map[string]time.Time{}}, nil
}

var page = template.Must(template.New("page").Parse(markup))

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
		if r.URL.Path == "/style.css" {
			w.Header().Set("Content-Type", "text/css")
			w.Write([]byte(css))
			return
		}
		if r.Method == "POST" {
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
		cookie, _ := r.Cookie("sessao")
		if cookie == nil || !a.valid(cookie.Value) {
			http.Redirect(w, r, "/login", 303)
			return
		}
		if r.URL.Path == "/sair" && r.Method == "POST" {
			a.mu.Lock()
			delete(a.sessions, cookie.Value)
			a.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: "sessao", Path: "/", MaxAge: -1, HttpOnly: true})
			http.Redirect(w, r, "/login", 303)
			return
		}
		a.manage(w, r)
	}))
}
func (a *app) valid(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Before(a.sessions[id])
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if r.Method == "POST" {
		a.mu.Lock()
		now := time.Now()
		hash := sha256.Sum256([]byte(r.PostForm.Get("senha")))
		switch {
		case now.Before(a.retry):
			msg = "Aguarde um minuto antes de tentar novamente."
		case subtle.ConstantTimeCompare(hash[:], a.password[:]) != 1:
			msg = "Senha incorreta."
			a.failures++
			if a.failures >= 5 {
				a.retry = now.Add(time.Minute)
				a.failures = 0
			}
		default:
			a.failures = 0
			for key, end := range a.sessions {
				if now.After(end) {
					delete(a.sessions, key)
				}
			}
			id := rand.Text()
			a.sessions[id] = now.Add(12 * time.Hour)
			http.SetCookie(w, &http.Cookie{Name: "sessao", Value: id, Path: "/", HttpOnly: true, Secure: r.TLS != nil || os.Getenv("GESTOR_HTTPS") == "1", SameSite: http.SameSiteStrictMode})
		}
		a.mu.Unlock()
		if msg == "" {
			http.Redirect(w, r, "/", 303)
			return
		}
	}
	render(w, map[string]any{"Login": true, "Error": msg, "Title": "Acesso do responsável"})
}
