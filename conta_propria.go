package main

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"time"

	"github.com/mattn/go-sqlite3"
)

type accountPage struct{ Error, Message, Login, Name, Email, Note string }

var registerTemplate = template.Must(template.New("cadastro").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Solicitar cadastro</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="login"><div><h1>Solicitar cadastro</h1><p>O administrador precisa aprovar sua solicitação e vincular as crianças antes do acesso.</p>{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}{{if .Message}}<p role="status">{{.Message}}</p><a href="/login">Voltar ao acesso</a>{{else}}<form method="post" class="box"><label>Nome completo<input name="nome" value="{{.Name}}" maxlength="120" required></label><label>E-mail para contato<input name="email" type="email" value="{{.Email}}" required></label><label>Usuário<input name="usuario" value="{{.Login}}" minlength="3" maxlength="40" autocomplete="username" required></label><label>Informações para identificar a família (opcional)<textarea name="observacao" maxlength="1000">{{.Note}}</textarea></label><label>Senha (mínimo de 12 caracteres)<input name="senha" type="password" autocomplete="new-password" minlength="12" maxlength="256" required></label><label>Confirme a senha<input name="confirmacao" type="password" autocomplete="new-password" minlength="12" maxlength="256" required></label><button>Enviar solicitação</button></form><p><a href="/login">Voltar ao acesso</a></p>{{end}}</div></main></body></html>`))

var passwordTemplate = template.Must(template.New("senha").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Alterar senha</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="planning"><h1>Alterar minha senha</h1><p>Após a alteração, entre novamente em seus dispositivos.</p>{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}<form method="post" class="box"><label>Senha atual<input name="atual" type="password" autocomplete="current-password" required></label><label>Nova senha<input name="nova" type="password" autocomplete="new-password" minlength="12" maxlength="256" required></label><label>Confirme a nova senha<input name="confirmacao" type="password" autocomplete="new-password" minlength="12" maxlength="256" required></label><button>Alterar senha</button></form><p><a href="/">Voltar ao início</a></p></main></body></html>`))

func (a *app) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Método inválido", 405)
		return
	}
	v := accountPage{}
	if r.Method == http.MethodPost {
		v.Login, v.Name, v.Email, v.Note = r.FormValue("usuario"), r.FormValue("nome"), r.FormValue("email"), r.FormValue("observacao")
		password := r.FormValue("senha")
		if password != r.FormValue("confirmacao") {
			v.Error = "A confirmação da senha não confere."
		} else {
			a.mu.Lock()
			limit := a.limits[-2]
			if time.Now().Before(limit.retry) {
				v.Error = "Aguarde um minuto antes de tentar novamente."
			} else {
				limit.failures++
				if limit.failures >= 5 {
					limit = throttle{retry: time.Now().Add(time.Minute)}
				}
				a.limits[-2] = limit
			}
			a.mu.Unlock()
			if v.Error == "" {
				err := a.registerResponsible(registrationCommand{Login: v.Login, Name: v.Name, Email: v.Email, Note: v.Note, Password: password})
				var business *serviceError
				var dbErr sqlite3.Error
				switch {
				case err == nil:
					v.Message = "Solicitação recebida. Aguarde a aprovação do administrador."
				case errors.As(err, &business) && business.code == 400:
					v.Error = business.message
				case errors.As(err, &dbErr) && dbErr.Code == sqlite3.ErrConstraint:
					v.Error = "Não foi possível usar esse nome de usuário. Escolha outro."
				default:
					log.Print("Falha ao registrar solicitação: ", err)
					http.Error(w, "Não foi possível registrar a solicitação.", 500)
					return
				}
			}
		}
	}
	if err := registerTemplate.Execute(w, v); err != nil {
		log.Print("Falha ao renderizar cadastro: ", err)
	}
}

func (a *app) ownPassword(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Método inválido", 405)
		return
	}
	v := accountPage{}
	if r.Method == http.MethodPost {
		bucket := -1000 - u.ID
		a.mu.Lock()
		limit := a.limits[bucket]
		if time.Now().Before(limit.retry) {
			a.mu.Unlock()
			v.Error = "Aguarde um minuto antes de tentar novamente."
			if err := passwordTemplate.Execute(w, v); err != nil {
				log.Print("Falha ao renderizar senha: ", err)
			}
			return
		}
		limit.failures++
		if limit.failures >= 5 {
			limit = throttle{retry: time.Now().Add(time.Minute)}
		}
		a.limits[bucket] = limit
		a.mu.Unlock()
		err := a.changeOwnPassword(u, r.FormValue("atual"), r.FormValue("nova"), r.FormValue("confirmacao"))
		a.mu.Lock()
		if err == nil {
			delete(a.limits, bucket)
		}
		a.mu.Unlock()
		if err == nil {
			http.SetCookie(w, &http.Cookie{Name: "sessao", Path: "/", MaxAge: -1, HttpOnly: true})
			http.Redirect(w, r, "/login?senha_alterada=1", 303)
			return
		}
		var business *serviceError
		if errors.As(err, &business) && business.code == 400 {
			v.Error = business.message
		} else {
			respondServiceError(w, r, err)
			return
		}
	}
	if err := passwordTemplate.Execute(w, v); err != nil {
		log.Print("Falha ao renderizar senha: ", err)
	}
}
