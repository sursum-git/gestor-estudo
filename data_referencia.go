package main

import (
	"html/template"
	"net/http"
	"strconv"
	"time"
)

type familyChoice struct {
	ID, Name string
	Selected bool
}
type referenceFamily struct {
	ID, Name, Date    string
	Custom            bool
	Children, Members []familyChoice
}
type referenceView struct {
	Admin             bool
	Global            string
	GlobalCustom      bool
	Families          []referenceFamily
	Children, Members []row
}

var referenceTemplate = template.Must(template.New("referencia").Parse(`<!doctype html><html lang="pt-br"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Data de referência</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="planning"><h1>Data de referência</h1><p><a href="/cadastros">Voltar aos cadastros</a></p><p>A data avança com o calendário. A data própria da família prevalece sobre a geral. A alteração afeta planejamento, registros e avisos, inclusive e-mails e notificações, para todas as pessoas abrangidas.</p>{{if .Admin}}<section class="box"><h2>Data geral</h2><p>{{if .GlobalCustom}}Data de teste em uso: {{.Global}}{{else}}Usando data real: {{.Global}}{{end}}</p><form method="post"><input type="hidden" name="acao" value="data"><label>Data de referência <input type="date" name="data" value="{{.Global}}" required></label><button>Aplicar data geral</button></form><form method="post"><input type="hidden" name="acao" value="data"><button>Voltar à data real</button></form></section><section class="box"><h2>Nova família</h2><p>Os vínculos de família não concedem acesso às crianças: mantenha os acessos dos responsáveis no cadastro de usuários.</p><form method="post"><input type="hidden" name="acao" value="familia"><label>Nome <input name="nome" required maxlength="120"></label><fieldset><legend>Crianças</legend>{{range .Children}}<label><input type="checkbox" name="filhos" value="{{.ID}}"> {{index .Cells 0}}</label>{{end}}</fieldset><fieldset><legend>Responsáveis</legend>{{range .Members}}<label><input type="checkbox" name="responsaveis" value="{{.ID}}"> {{index .Cells 0}}</label>{{end}}</fieldset><button>Criar família</button></form></section>{{end}}{{range .Families}}<section class="box"><h2>{{.Name}}</h2><p>{{if .Custom}}Data própria: {{.Date}}{{else}}Usando data geral: {{.Date}}{{end}}</p><form method="post"><input type="hidden" name="acao" value="data"><input type="hidden" name="familia" value="{{.ID}}"><label>Data da família <input type="date" name="data" value="{{.Date}}" required></label><button>Aplicar à família</button></form><form method="post"><input type="hidden" name="acao" value="data"><input type="hidden" name="familia" value="{{.ID}}"><button>Usar data geral</button></form>{{if $.Admin}}<details><summary>Editar vínculos</summary><form method="post"><input type="hidden" name="acao" value="familia"><input type="hidden" name="familia" value="{{.ID}}"><label>Nome <input name="nome" value="{{.Name}}" required maxlength="120"></label><fieldset><legend>Crianças</legend>{{range .Children}}<label><input type="checkbox" name="filhos" value="{{.ID}}" {{if .Selected}}checked{{end}}> {{.Name}}</label>{{end}}</fieldset><fieldset><legend>Responsáveis</legend>{{range .Members}}<label><input type="checkbox" name="responsaveis" value="{{.ID}}" {{if .Selected}}checked{{end}}> {{.Name}}</label>{{end}}</fieldset><button>Salvar vínculos</button></form></details>{{end}}</section>{{end}}</main></body></html>`))

func (a *app) referenceDatePage(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID != 0 && u.Role != "Responsável" {
		http.NotFound(w, r)
		return
	}
	if r.Method == "POST" {
		var err error
		switch r.FormValue("acao") {
		case "data":
			err = a.setReferenceDate(u, r.FormValue("familia"), r.FormValue("data"))
		case "familia":
			err = a.saveFamily(u, r.FormValue("familia"), r.FormValue("nome"), r.PostForm["filhos"], r.PostForm["responsaveis"])
		default:
			err = invalidService("Ação inválida")
		}
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		http.Redirect(w, r, "/data-referencia", http.StatusSeeOther)
		return
	}
	v := referenceView{Admin: u.ID == 0}
	now, active, err := a.referenceNow("")
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Global = now.Format(time.DateOnly)
	v.GlobalCustom = active
	if v.Admin {
		v.Children, err = a.list(`SELECT id,nome FROM filhos ORDER BY nome`)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		v.Members, err = a.list(`SELECT id,login FROM usuarios WHERE perfil='Responsável' AND ativo=1 ORDER BY login`)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
	}
	families, err := a.list(`SELECT f.id,f.nome,coalesce(CAST(f.deslocamento AS TEXT),'') FROM familias f WHERE ?=0 OR EXISTS(SELECT 1 FROM familia_responsaveis x WHERE x.familia=f.id AND x.usuario=?) ORDER BY f.nome`, u.ID, u.ID)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	for _, f := range families {
		view := referenceFamily{ID: f.ID, Name: f.Cells[0], Date: v.Global, Custom: f.Cells[1] != ""}
		if view.Custom {
			offset, e := strconv.Atoi(f.Cells[1])
			if e != nil {
				respondServiceError(w, r, e)
				return
			}
			view.Date = time.Now().AddDate(0, 0, offset).Format(time.DateOnly)
		}
		if v.Admin {
			childLinks, e := a.list(`SELECT filho,CAST(familia AS TEXT) FROM familia_criancas WHERE familia=?`, f.ID)
			if e != nil {
				respondServiceError(w, r, e)
				return
			}
			memberLinks, e := a.list(`SELECT usuario,CAST(familia AS TEXT) FROM familia_responsaveis WHERE familia=?`, f.ID)
			if e != nil {
				respondServiceError(w, r, e)
				return
			}
			for _, c := range v.Children {
				selected := false
				for _, l := range childLinks {
					if l.ID == c.ID {
						selected = true
					}
				}
				view.Children = append(view.Children, familyChoice{ID: c.ID, Name: c.Cells[0], Selected: selected})
			}
			for _, m := range v.Members {
				selected := false
				for _, l := range memberLinks {
					if l.ID == m.ID {
						selected = true
					}
				}
				view.Members = append(view.Members, familyChoice{ID: m.ID, Name: m.Cells[0], Selected: selected})
			}
		}
		v.Families = append(v.Families, view)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = referenceTemplate.Execute(w, v)
}
