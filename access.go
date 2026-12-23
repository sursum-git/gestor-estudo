package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"regexp"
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
	a.mu.Lock()
	s, ok := a.sessions[cookie.Value]
	a.mu.Unlock()
	if !ok || !time.Now().Before(s.Expires) {
		return identity{}, false
	}
	u := s.User
	if u.ID != 0 {
		var valid bool
		err = a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM usuarios WHERE id=? AND ativo=1 AND versao=?)", u.ID, u.Version).Scan(&valid)
		if err != nil || !valid {
			return identity{}, false
		}
	}
	return u, true
}

func (a *app) authenticate(name, pw string) (identity, bool) {
	if name == "admin" {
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
			http.Redirect(w, r, "/", 303)
			return
		}
	}
	render(w, map[string]any{"Login": true, "Error": msg, "Title": "Acesso ao Gestor de Estudos"})
}

type accountsView struct {
	Users, Children, Classes  []row
	Selected, SelectedClasses map[string]bool
	ID, Name, Role, Error     string
	Active                    bool
}

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,39}$`)

func (a *app) accounts(w http.ResponseWriter, r *http.Request) {
	v := accountsView{ID: r.URL.Query().Get("id"), Active: true, Selected: map[string]bool{}, SelectedClasses: map[string]bool{}}
	var err error
	if v.ID != "" {
		err = a.db.QueryRow("SELECT login,perfil,ativo FROM usuarios WHERE id=?", v.ID).Scan(&v.Name, &v.Role, &v.Active)
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		links, err := a.list("SELECT filho FROM acessos WHERE usuario=?", v.ID)
		if err != nil {
			fail(w, err)
			return
		}
		for _, l := range links {
			v.Selected[l.ID] = true
		}
		links, err = a.list("SELECT turma FROM turma_professor WHERE usuario=?", v.ID)
		if err != nil {
			fail(w, err)
			return
		}
		for _, l := range links {
			v.SelectedClasses[l.ID] = true
		}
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
		switch {
		case !validName.MatchString(v.Name) || v.Name == "admin":
			v.Error = "Use de 3 a 40 letras sem acentos, números, pontos, hífens ou sublinhados. O nome admin é reservado."
		case v.Role != "Responsável" && v.Role != "Professor particular":
			v.Error = "Escolha o perfil."
		case v.Active && v.Role == "Responsável" && len(v.Selected) == 0:
			v.Error = "Selecione pelo menos um filho para ativar o acesso."
		case v.Active && v.Role == "Professor particular" && len(v.Selected) == 0 && len(v.SelectedClasses) == 0:
			v.Error = "Selecione pelo menos um filho ou uma turma para ativar o acesso."
		case (v.ID == "" || pw != "") && len([]rune(pw)) < 12:
			v.Error = "Use uma senha com pelo menos 12 caracteres."
		default:
			err = a.saveAccount(v, pw)
			if err == nil {
				http.Redirect(w, r, "/usuarios", 303)
				return
			}
			var se sqlite3.Error
			if !errors.As(err, &se) || se.Code != sqlite3.ErrConstraint {
				fail(w, err)
				return
			}
			v.Error = "Confira se o usuário já existe e se os filhos selecionados ainda estão cadastrados."
		}
	}
	v.Children, err = a.list(refs["filho"])
	if err != nil {
		fail(w, err)
		return
	}
	v.Classes, err = a.list(`SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turmas t JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`)
	if err != nil {
		fail(w, err)
		return
	}
	v.Users, err = a.list(`SELECT u.id,u.login,u.perfil,CASE u.ativo WHEN 1 THEN 'Ativo' ELSE 'Inativo' END,
 coalesce(group_concat(f.nome,', '),'Sem vínculos') FROM usuarios u LEFT JOIN acessos x ON x.usuario=u.id LEFT JOIN filhos f ON f.id=x.filho GROUP BY u.id ORDER BY u.login`)
	if err != nil {
		fail(w, err)
		return
	}
	render(w, map[string]any{"Title": "Usuários", "Sections": sections, "Accounts": v, "Section": section{}})
}
func (a *app) saveAccount(v accountsView, pw string) error {
	var salt string
	var key []byte
	if pw != "" {
		salt = rand.Text()
		key = keyFor(pw, salt)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := v.ID
	if id == "" {
		result, err := tx.Exec("INSERT INTO usuarios(login,perfil,ativo,salt,senha) VALUES(?,?,?,?,?)", v.Name, v.Role, v.Active, salt, key)
		if err != nil {
			return err
		}
		n, err := result.LastInsertId()
		if err != nil {
			return err
		}
		id = strconv.FormatInt(n, 10)
	} else {
		_, err = tx.Exec("UPDATE usuarios SET login=?,perfil=?,ativo=?,versao=versao+1,salt=coalesce(nullif(?,''),salt),senha=coalesce(?,senha) WHERE id=?", v.Name, v.Role, v.Active, salt, key, id)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM acessos WHERE usuario=?", id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM turma_professor WHERE usuario=?", id); err != nil {
		return err
	}
	for child := range v.Selected {
		if _, err = tx.Exec("INSERT INTO acessos(usuario,filho) VALUES(?,?)", id, child); err != nil {
			return err
		}
	}
	if v.Role == "Professor particular" {
		for class := range v.SelectedClasses {
			if _, err = tx.Exec("INSERT INTO turma_professor(usuario,turma) VALUES(?,?)", id, class); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
