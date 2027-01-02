package main

import (
	"errors"
	"html/template"
	"net/http"
	"strconv"
)

const comunicadosSchema = `
CREATE TABLE IF NOT EXISTS comunicados(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 escola INTEGER NOT NULL REFERENCES escolas(id),
 turma INTEGER REFERENCES turmas(id),
 recebido_em TEXT NOT NULL,
 titulo TEXT NOT NULL,
 texto TEXT NOT NULL DEFAULT '',
 autor INTEGER NOT NULL,
 criado_em TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS comunicado_revisoes(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 comunicado INTEGER NOT NULL REFERENCES comunicados(id),
 texto TEXT NOT NULL,
 autor INTEGER NOT NULL,
 criado_em TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS comunicado_imagens(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 comunicado INTEGER NOT NULL REFERENCES comunicados(id),
 imagem BLOB NOT NULL,
 mime TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS comunicado_tarefas(
 comunicado INTEGER NOT NULL REFERENCES comunicados(id),
 agenda INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE,
 PRIMARY KEY(comunicado,agenda)
);
`

func (a *app) canReadNotice(user identity, notice int) (bool, error) {
	return canReadNoticeDB(a.db, user, notice)
}

func canReadNoticeDB(db recordDB, user identity, notice int) (bool, error) {
	if user.ID == 0 {
		if user.Role != "Administrador" {
			return false, nil
		}
		var exists bool
		err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM comunicados WHERE id=?)", notice).Scan(&exists)
		return exists, err
	}
	var allowed bool
	err := db.QueryRow(`SELECT EXISTS(
 SELECT 1 FROM comunicados c JOIN matriculas m ON m.escola=c.escola
 JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 WHERE c.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável'
 AND m.estado='Ativa' AND (c.turma IS NULL OR c.turma=m.turma_id)
 UNION ALL
 SELECT 1 FROM comunicados c JOIN turmas t ON t.escola=c.escola AND (c.turma IS NULL OR c.turma=t.id) JOIN turma_professor tp ON tp.turma=t.id
 JOIN usuarios u ON u.id=tp.usuario WHERE c.id=? AND u.id=? AND u.versao=? AND u.ativo=1
 AND u.perfil='Professor particular')`, notice, user.ID, user.Version, notice, user.ID, user.Version).Scan(&allowed)
	return allowed, err
}

type noticePage struct {
	User                       identity
	Rows, Enrollments, Classes []row
	Error                      string
}

type noticeDetail struct {
	ID, Title, Text, Received, Audience string
	CanEdit                             bool
	Images, History, Enrollments, Tasks []row
	Types                               []string
}

var detailTemplate = template.Must(template.New("notice-detail").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Comunicado</title><link rel="stylesheet" href="/style.css"><script src="/avisos-estudo.js" defer></script><script src="/interface.js"></script></head><body><main><header><div><h1>{{.Title}}</h1><p>{{.Received}} · {{.Audience}}</p></div><a href="/comunicados">Voltar aos comunicados</a></header><section class="box journal"><p>{{.Text}}</p>{{range .Images}}<a href="/comunicado-imagem?id={{.ID}}" target="_blank" rel="noopener"><img class="snapshot" src="/comunicado-imagem?id={{.ID}}" alt="Imagem do comunicado"></a>{{end}}</section>
{{if .CanEdit}}<form method="post" enctype="multipart/form-data" action="/comunicado-imagem?comunicado={{.ID}}" class="box editor"><label>Anexar imagem JPEG ou PNG<input type="file" name="imagem" accept="image/jpeg,image/png" required></label><button>Anexar</button></form><form method="post" action="/comunicados?id={{.ID}}" class="box editor"><label>Atualização<textarea name="texto" required maxlength="4000"></textarea></label><button name="acao" value="atualizar">Registrar atualização</button></form>{{end}}
<section class="box journal"><h2>Histórico de alterações</h2>{{range .History}}<p>{{index .Cells 0}} · {{index .Cells 1}}</p>{{else}}<p>Sem alterações.</p>{{end}}</section><section class="box journal"><h2>Tarefas vinculadas</h2>{{range .Tasks}}<p>{{index .Cells 0}} · {{index .Cells 1}}</p>{{else}}<p>Nenhuma tarefa vinculada.</p>{{end}}</section>
{{if .Enrollments}}<form method="post" action="/comunicados?id={{.ID}}" class="box editor"><h2>Criar tarefa para o aluno</h2><label>Matrícula<select name="matricula" required>{{range .Enrollments}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label><label>Dia do registro<input type="date" name="dia" required></label><label>Prazo<input type="date" name="prazo"></label><label>Tipo<select name="tipo">{{range .Types}}<option>{{.}}</option>{{end}}</select></label><label>Título<input name="titulo" required maxlength="500"></label><label>Detalhes<textarea name="detalhes" maxlength="4000"></textarea></label><button name="acao" value="tarefa">Criar tarefa</button></form>{{end}}</main></body></html>`))

var noticeTemplate = template.Must(template.New("notices").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Comunicados</title><link rel="stylesheet" href="/style.css"><script src="/avisos-estudo.js" defer></script><script src="/interface.js"></script></head><body><main><header><div><h1>Comunicados</h1><p>Informações gerais da turma ou escola. Recados individuais ficam na agenda.</p></div><a href="/">Voltar ao início</a></header>
{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}
<form method="post" class="box editor"><h2>Novo comunicado</h2><p>Selecione o vínculo e indique o público.</p>{{if eq .User.Role "Professor particular"}}<label>Turma<select name="turma_professor" required><option value="">Selecione</option>{{range .Classes}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label>{{else}}<label>Matrícula<select name="matricula" required><option value="">Selecione</option>{{range .Enrollments}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label>{{end}}<label>Público<select name="publico"><option value="turma">Turma</option><option value="escola">Escola inteira</option></select></label><label>Recebido em<input type="date" name="data" required></label><label>Título<input name="titulo" required maxlength="500"></label><label>Texto<textarea name="texto" maxlength="4000"></textarea></label><button name="acao" value="criar">Salvar comunicado</button></form>
{{range .Rows}}<article class="box journal"><h2>{{index .Cells 0}}</h2><p>{{index .Cells 1}} · {{index .Cells 2}}</p><p>{{index .Cells 3}}</p><a href="/comunicados?id={{.ID}}">Abrir comunicado</a></article>{{else}}<p>Nenhum comunicado disponível.</p>{{end}}</main></body></html>`))

func (a *app) notices(w http.ResponseWriter, r *http.Request, u identity) {
	if r.URL.Path == "/comunicado-imagem" {
		a.noticeImage(w, r, u)
		return
	}
	if r.URL.Query().Get("id") != "" {
		a.noticeDetail(w, r, u)
		return
	}
	v := noticePage{User: u}
	var err error
	v.Enrollments, v.Classes, err = a.noticeAudienceOptions(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	if r.Method == http.MethodPost && r.PostForm.Get("acao") == "criar" {
		c := noticeCommand{Enrollment: r.PostForm.Get("matricula"), TeacherClass: r.PostForm.Get("turma_professor"), Scope: r.PostForm.Get("publico"), Date: r.PostForm.Get("data"), Title: r.PostForm.Get("titulo"), Text: r.PostForm.Get("texto")}
		err = a.createNotice(u, c)
		if err == nil {
			http.Redirect(w, r, "/comunicados", http.StatusSeeOther)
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
	v.Rows, err = a.listNotices(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err = noticeTemplate.Execute(w, v); err != nil {
		return
	}
}

func (a *app) noticeDetail(w http.ResponseWriter, r *http.Request, u identity) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	v, err := a.getNoticeDetail(u, id)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	if r.Method == http.MethodPost {
		switch r.PostForm.Get("acao") {
		case "atualizar":
			err = a.updateNotice(u, id, r.PostForm.Get("texto"))
		case "tarefa":
			err = a.createNoticeTask(u, id, noticeTask{Enrollment: r.PostForm.Get("matricula"), Day: r.PostForm.Get("dia"), Deadline: r.PostForm.Get("prazo"), Title: r.PostForm.Get("titulo"), Kind: r.PostForm.Get("tipo"), Details: r.PostForm.Get("detalhes")})
		default:
			err = invalidService("Ação inválida")
		}
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		http.Redirect(w, r, "/comunicados?id="+strconv.Itoa(id), http.StatusSeeOther)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = detailTemplate.Execute(w, v)
}

func (a *app) noticeImage(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method == http.MethodGet {
		p, err := a.getNoticeImage(u, r.URL.Query().Get("id"))
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", p.mime)
		w.Header().Set("Content-Disposition", "inline")
		_, _ = w.Write(p.data)
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("comunicado"))
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	if err = authorizeNoticeEditorDB(a.db, u, id); err != nil {
		respondServiceError(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 13<<20)
	if err = r.ParseMultipartForm(4 << 20); err != nil {
		http.Error(w, "Imagem inválida", 400)
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["imagem"]
	if len(files) != 1 {
		http.Error(w, "Selecione uma imagem", 400)
		return
	}
	p, err := readPhoto(files[0])
	if err != nil {
		http.Error(w, "Imagem inválida", 400)
		return
	}
	if err = a.saveNoticeImage(u, id, p.data); err != nil {
		respondServiceError(w, r, err)
		return
	}
	http.Redirect(w, r, "/comunicados?id="+strconv.Itoa(id), 303)
}
