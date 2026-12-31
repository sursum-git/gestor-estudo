package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mattn/go-sqlite3"
)

const accessSchema = `
CREATE TABLE IF NOT EXISTS usuarios(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 login TEXT NOT NULL UNIQUE COLLATE NOCASE,
 perfil TEXT NOT NULL CHECK(perfil IN ('Responsável','Professor particular')),
 salt TEXT NOT NULL, senha BLOB NOT NULL, ativo INTEGER NOT NULL DEFAULT 1,
 versao INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS acessos(
 usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
 filho INTEGER NOT NULL REFERENCES filhos(id) ON DELETE CASCADE,
 PRIMARY KEY(usuario,filho));
CREATE TABLE IF NOT EXISTS cadastro_solicitacoes(
 usuario INTEGER PRIMARY KEY REFERENCES usuarios(id) ON DELETE CASCADE,
 nome TEXT NOT NULL, email TEXT NOT NULL, observacao TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'Pendente' CHECK(status IN ('Pendente','Aprovado')),
 criado_em TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS admin_credencial(
 id INTEGER PRIMARY KEY CHECK(id=1), salt TEXT NOT NULL, senha BLOB NOT NULL, versao INTEGER NOT NULL);
`

type identity struct {
	ID, Version int
	Name, Role  string
}
type session struct {
	User    identity
	Expires time.Time
}
type throttle struct {
	failures int
	retry    time.Time
}

func keyFor(password, salt string) []byte {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	}
	return key
}

func (a *app) current(r *http.Request) (identity, bool) {
	cookie, err := r.Cookie("sessao")
	if err != nil {
		return identity{}, false
	}
	principal, err := a.principalFromSession(cookie.Value)
	if err != nil {
		return identity{}, false
	}
	u, err := principal.resolve(a)
	return u, err == nil
}

func (a *app) authenticate(name, pw string) (identity, bool) {
	if name == "admin" {
		var salt string
		var key []byte
		var version int
		err := a.db.QueryRow(`SELECT salt,senha,versao FROM admin_credencial WHERE id=1`).Scan(&salt, &key, &version)
		if err == nil {
			return identity{Name: "admin", Role: "Administrador", Version: version}, subtle.ConstantTimeCompare(keyFor(pw, salt), key) == 1
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return identity{}, false
		}
		hash := sha256.Sum256([]byte(pw))
		return identity{Name: "admin", Role: "Administrador"}, subtle.ConstantTimeCompare(hash[:], a.password[:]) == 1
	}
	var u identity
	var salt string
	var key []byte
	err := a.db.QueryRow("SELECT id,versao,login,perfil,salt,senha FROM usuarios WHERE login=? AND ativo=1", name).Scan(&u.ID, &u.Version, &u.Name, &u.Role, &salt, &key)
	candidate := keyFor(pw, salt)
	return u, err == nil && subtle.ConstantTimeCompare(candidate, key) == 1
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	msg := ""
	retorno := safeTaskReturn(r.FormValue("retorno"))
	if r.Method == "POST" {
		name := strings.ToLower(strings.TrimSpace(r.PostForm.Get("usuario")))
		if name == "" {
			name = "admin"
		}
		// Contas existentes têm limites separados. Nomes desconhecidos dividem um único contador.
		bucket := 0
		if name != "admin" {
			if err := a.db.QueryRow("SELECT id FROM usuarios WHERE login=? AND ativo=1", name).Scan(&bucket); err != nil {
				bucket = -1
			}
		}
		a.mu.Lock()
		now := time.Now()
		limit := a.limits[bucket]
		if now.Before(limit.retry) {
			msg = "Aguarde um minuto antes de tentar novamente."
		} else if u, ok := a.authenticate(name, r.PostForm.Get("senha")); !ok {
			msg = "Senha incorreta ou usuário inválido."
			limit.failures++
			if limit.failures >= 5 {
				limit = throttle{retry: now.Add(time.Minute)}
			}
		} else {
			limit = throttle{}
			for k, s := range a.sessions {
				if now.After(s.Expires) {
					delete(a.sessions, k)
				}
			}
			id := rand.Text()
			a.sessions[id] = session{u, now.Add(12 * time.Hour)}
			http.SetCookie(w, &http.Cookie{Name: "sessao", Value: id, Path: "/", HttpOnly: true, Secure: r.TLS != nil || os.Getenv("GESTOR_HTTPS") == "1", SameSite: http.SameSiteStrictMode})
		}
		a.limits[bucket] = limit
		a.mu.Unlock()
		if msg == "" {
			if retorno == "" {
				retorno = "/"
			}
			http.Redirect(w, r, retorno, 303)
			return
		}
	}
	render(w, map[string]any{"Login": true, "Error": msg, "ReturnTo": retorno, "Title": "Acesso ao Gestor de Estudos"})
}

// Apenas links internos de tarefas podem sobreviver ao login.
func safeTaskReturn(raw string) string {
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Path != "/tarefa" || u.Fragment != "" {
		return ""
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 1 || len(q["id"]) != 1 {
		return ""
	}
	id, err := strconv.Atoi(q.Get("id"))
	if err != nil || id < 1 {
		return ""
	}
	return "/tarefa?id=" + strconv.Itoa(id)
}

type accountsView struct {
	Users, Children, Classes, Pending []row
	Selected, SelectedClasses         map[string]bool
	ID, Name, Role, Error             string
	Active                            bool
}

func (a *app) accounts(w http.ResponseWriter, r *http.Request, actor identity) {
	v := accountsView{ID: r.URL.Query().Get("id"), Active: true, Selected: map[string]bool{}, SelectedClasses: map[string]bool{}}
	var err error
	if v.ID != "" {
		detail, e := a.getAccount(actor, v.ID)
		if e != nil {
			respondServiceError(w, r, e)
			return
		}
		v.Name, v.Role, v.Active, v.Selected, v.SelectedClasses = detail.Name, detail.Role, detail.Active, detail.Children, detail.Classes
	}
	if r.Method == "POST" {
		v.Name = strings.ToLower(strings.TrimSpace(r.PostForm.Get("usuario")))
		v.Role = r.PostForm.Get("perfil")
		v.Active = r.PostForm.Has("ativo")
		v.Selected = map[string]bool{}
		v.SelectedClasses = map[string]bool{}
		for _, id := range r.PostForm["filho"] {
			v.Selected[id] = true
		}
		for _, id := range r.PostForm["turma"] {
			v.SelectedClasses[id] = true
		}
		pw := r.PostForm.Get("senha")
		err = a.saveAccount(actor, accountCommand{ID: v.ID, Name: v.Name, Role: v.Role, Active: v.Active, Selected: v.Selected, SelectedClasses: v.SelectedClasses}, pw)
		if err == nil {
			http.Redirect(w, r, "/usuarios", 303)
			return
		}
		var business *serviceError
		var se sqlite3.Error
		if errors.As(err, &business) && business.code == 400 {
			v.Error = business.message
		} else if errors.As(err, &se) && se.Code == sqlite3.ErrConstraint {
			v.Error = "Confira se o usuário já existe e se os filhos selecionados ainda estão cadastrados."
		} else {
			respondServiceError(w, r, err)
			return
		}
	}
	v.Children, v.Classes, v.Users, err = a.listAccountOptions(actor)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Pending, err = a.list(`SELECT s.usuario,s.nome,s.email,s.observacao,u.login FROM cadastro_solicitacoes s JOIN usuarios u ON u.id=s.usuario WHERE s.status='Pendente' ORDER BY s.criado_em,s.usuario`)
	if err != nil {
		fail(w, err)
		return
	}
	render(w, map[string]any{"Title": "Usuários", "Sections": sections, "Accounts": v, "Section": section{}})
}
