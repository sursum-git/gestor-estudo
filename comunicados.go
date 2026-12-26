package main

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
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
	if user.ID == 0 {
		var exists bool
		err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM comunicados WHERE id=?)", notice).Scan(&exists)
		return exists, err
	}
	var allowed bool
	err := a.db.QueryRow(`SELECT EXISTS(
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

var detailTemplate = template.Must(template.New("notice-detail").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Comunicado</title><link rel="stylesheet" href="/style.css"></head><body><main><header><div><h1>{{.Title}}</h1><p>{{.Received}} · {{.Audience}}</p></div><a href="/comunicados">Voltar aos comunicados</a></header><section class="box journal"><p>{{.Text}}</p>{{range .Images}}<a href="/comunicado-imagem?id={{.ID}}" target="_blank" rel="noopener"><img class="snapshot" src="/comunicado-imagem?id={{.ID}}" alt="Imagem do comunicado"></a>{{end}}</section>
{{if .CanEdit}}<form method="post" enctype="multipart/form-data" action="/comunicado-imagem?comunicado={{.ID}}" class="box editor"><label>Anexar imagem JPEG ou PNG<input type="file" name="imagem" accept="image/jpeg,image/png" required></label><button>Anexar</button></form><form method="post" action="/comunicados?id={{.ID}}" class="box editor"><label>Atualização<textarea name="texto" required maxlength="4000"></textarea></label><button name="acao" value="atualizar">Registrar atualização</button></form>{{end}}
<section class="box journal"><h2>Histórico de alterações</h2>{{range .History}}<p>{{index .Cells 0}} · {{index .Cells 1}}</p>{{else}}<p>Sem alterações.</p>{{end}}</section><section class="box journal"><h2>Tarefas vinculadas</h2>{{range .Tasks}}<p>{{index .Cells 0}} · {{index .Cells 1}}</p>{{else}}<p>Nenhuma tarefa vinculada.</p>{{end}}</section>
{{if .Enrollments}}<form method="post" action="/comunicados?id={{.ID}}" class="box editor"><h2>Criar tarefa para o aluno</h2><label>Matrícula<select name="matricula" required>{{range .Enrollments}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label><label>Dia do registro<input type="date" name="dia" required></label><label>Prazo<input type="date" name="prazo"></label><label>Tipo<select name="tipo">{{range .Types}}<option>{{.}}</option>{{end}}</select></label><label>Título<input name="titulo" required maxlength="500"></label><label>Detalhes<textarea name="detalhes" maxlength="4000"></textarea></label><button name="acao" value="tarefa">Criar tarefa</button></form>{{end}}</main></body></html>`))

var noticeTemplate = template.Must(template.New("notices").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Comunicados</title><link rel="stylesheet" href="/style.css"></head><body><main><header><div><h1>Comunicados</h1><p>Informações gerais da turma ou escola. Recados individuais ficam na agenda.</p></div><a href="/">Voltar ao início</a></header>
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
	if u.ID == 0 {
		v.Enrollments, err = a.list("SELECT id,descricao FROM vinculos ORDER BY descricao")
	} else if u.Role == "Responsável" {
		v.Enrollments, err = a.list(`SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY v.descricao`, u.ID, u.Version)
	} else if u.Role == "Professor particular" {
		v.Classes, err = a.sharedClasses(u)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if r.Method == http.MethodPost && r.PostForm.Get("acao") == "criar" {
		enrollment := r.PostForm.Get("matricula")
		teacherClass := r.PostForm.Get("turma_professor")
		allowed := false
		for _, e := range v.Enrollments {
			if e.ID == enrollment {
				allowed = true
			}
		}
		if u.Role == "Professor particular" {
			for _, class := range v.Classes {
				if class.ID == teacherClass {
					allowed = true
				}
			}
		}
		if !allowed {
			http.NotFound(w, r)
			return
		}
		date, title, body := strings.TrimSpace(r.PostForm.Get("data")), strings.TrimSpace(r.PostForm.Get("titulo")), strings.TrimSpace(r.PostForm.Get("texto"))
		scope := r.PostForm.Get("publico")
		if _, e := time.Parse(time.DateOnly, date); e != nil || title == "" || len(title) > 500 || len(body) > 4000 || (scope != "turma" && scope != "escola") {
			v.Error = "Confira o título, a data e o público."
		} else {
			var school int
			var class sql.NullInt64
			var e error
			if u.Role == "Professor particular" {
				e = a.db.QueryRow("SELECT escola,id FROM turmas WHERE id=?", teacherClass).Scan(&school, &class)
			} else {
				e = a.db.QueryRow("SELECT escola,turma_id FROM matriculas WHERE id=?", enrollment).Scan(&school, &class)
			}
			if e != nil {
				fail(w, e)
				return
			}
			if scope == "turma" && !class.Valid {
				v.Error = "A matrícula precisa ter uma turma."
			} else {
				var audience any
				if scope == "turma" {
					audience = class.Int64
				}
				_, e = a.db.Exec("INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(?,?,?,?,?,?)", school, audience, date, title, body, u.ID)
				if e != nil {
					fail(w, e)
					return
				}
				http.Redirect(w, r, "/comunicados", 303)
				return
			}
		}
	}
	candidates, err := a.list(`SELECT c.id,c.titulo,c.recebido_em,e.nome || CASE WHEN c.turma IS NULL THEN ' · Escola' ELSE ' · Turma ' || t.nome END,c.texto FROM comunicados c JOIN escolas e ON e.id=c.escola LEFT JOIN turmas t ON t.id=c.turma ORDER BY c.recebido_em DESC,c.id DESC`)
	if err != nil {
		fail(w, err)
		return
	}
	for _, item := range candidates {
		id, e := strconv.Atoi(item.ID)
		if e != nil {
			fail(w, e)
			return
		}
		ok, e := a.canReadNotice(u, id)
		if e != nil {
			fail(w, e)
			return
		}
		if ok {
			v.Rows = append(v.Rows, item)
		}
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
	ok, err := a.canReadNotice(u, id)
	if err != nil {
		fail(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	var v noticeDetail
	var author, school int
	var class sql.NullInt64
	err = a.db.QueryRow(`SELECT c.id,c.titulo,c.texto,c.recebido_em,c.autor,c.escola,c.turma,e.nome || CASE WHEN c.turma IS NULL THEN ' · Escola' ELSE ' · Turma ' || t.nome END FROM comunicados c JOIN escolas e ON e.id=c.escola LEFT JOIN turmas t ON t.id=c.turma WHERE c.id=?`, id).Scan(&v.ID, &v.Title, &v.Text, &v.Received, &author, &school, &class, &v.Audience)
	if err != nil {
		fail(w, err)
		return
	}
	v.CanEdit = u.ID == 0 || u.ID == author
	v.Types = itemTypes
	if u.ID == 0 {
		v.Enrollments, err = a.list(`SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id WHERE m.escola=? AND (? IS NULL OR m.turma_id=?) AND m.estado='Ativa'`, school, class, class)
	} else if u.Role == "Responsável" {
		v.Enrollments, err = a.list(`SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.escola=? AND (? IS NULL OR m.turma_id=?) AND m.estado='Ativa' AND u.id=? AND u.versao=? AND u.ativo=1`, school, class, class, u.ID, u.Version)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if r.Method == http.MethodPost {
		switch r.PostForm.Get("acao") {
		case "atualizar":
			if !v.CanEdit {
				http.Error(w, "Sem permissão", 403)
				return
			}
			text := strings.TrimSpace(r.PostForm.Get("texto"))
			if text == "" || len(text) > 4000 {
				http.Error(w, "Texto inválido", 400)
				return
			}
			tx, e := a.db.Begin()
			if e != nil {
				fail(w, e)
				return
			}
			defer tx.Rollback()
			if _, e = tx.Exec("INSERT INTO comunicado_revisoes(comunicado,texto,autor) VALUES(?,?,?)", id, v.Text, u.ID); e != nil {
				fail(w, e)
				return
			}
			if _, e = tx.Exec("UPDATE comunicados SET texto=? WHERE id=?", text, id); e != nil {
				fail(w, e)
				return
			}
			if e = tx.Commit(); e != nil {
				fail(w, e)
				return
			}
		case "tarefa":
			enrollment := r.PostForm.Get("matricula")
			permitted := false
			for _, e := range v.Enrollments {
				if e.ID == enrollment {
					permitted = true
				}
			}
			if !permitted {
				http.NotFound(w, r)
				return
			}
			day, due, title, kind, details := strings.TrimSpace(r.PostForm.Get("dia")), strings.TrimSpace(r.PostForm.Get("prazo")), strings.TrimSpace(r.PostForm.Get("titulo")), r.PostForm.Get("tipo"), strings.TrimSpace(r.PostForm.Get("detalhes"))
			_, e := time.Parse(time.DateOnly, day)
			if e != nil || title == "" || len(title) > 500 || len(details) > 4000 || !contains(itemTypes, kind) {
				http.Error(w, "Dados inválidos", 400)
				return
			}
			if due != "" {
				if _, e = time.Parse(time.DateOnly, due); e != nil {
					http.Error(w, "Prazo inválido", 400)
					return
				}
			}
			tx, e := a.db.Begin()
			if e != nil {
				fail(w, e)
				return
			}
			defer tx.Rollback()
			if _, e = tx.Exec("INSERT OR IGNORE INTO dias(matricula,data) VALUES(?,?)", enrollment, day); e != nil {
				fail(w, e)
				return
			}
			var dayID int
			if e = tx.QueryRow("SELECT id FROM dias WHERE matricula=? AND data=?", enrollment, day).Scan(&dayID); e != nil {
				fail(w, e)
				return
			}
			result, e := tx.Exec(`INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(?,?,?,?,?,?,'','Pendente')`, enrollment, dayID, kind, title, details, due)
			if e != nil {
				fail(w, e)
				return
			}
			task, e := result.LastInsertId()
			if e != nil {
				fail(w, e)
				return
			}
			if _, e = tx.Exec("INSERT INTO comunicado_tarefas(comunicado,agenda) VALUES(?,?)", id, task); e != nil {
				fail(w, e)
				return
			}
			if e = tx.Commit(); e != nil {
				fail(w, e)
				return
			}
		default:
			http.Error(w, "Ação inválida", 400)
			return
		}
		http.Redirect(w, r, "/comunicados?id="+strconv.Itoa(id), 303)
		return
	}
	v.Images, err = a.list("SELECT id FROM comunicado_imagens WHERE comunicado=? ORDER BY id", id)
	if err != nil {
		fail(w, err)
		return
	}
	v.History, err = a.list("SELECT id,criado_em,texto FROM comunicado_revisoes WHERE comunicado=? ORDER BY id DESC", id)
	if err != nil {
		fail(w, err)
		return
	}
	// Tarefas são filtradas pelo filho autorizado, sem expor a agenda de outras famílias.
	if u.ID == 0 {
		v.Tasks, err = a.list(`SELECT i.id,i.titulo,v.descricao FROM comunicado_tarefas ct JOIN agenda i ON i.id=ct.agenda JOIN vinculos v ON v.id=i.matricula WHERE ct.comunicado=?`, id)
	} else {
		v.Tasks, err = a.list(`SELECT DISTINCT i.id,i.titulo,v.descricao FROM comunicado_tarefas ct JOIN agenda i ON i.id=ct.agenda JOIN matriculas m ON m.id=i.matricula JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE ct.comunicado=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável'`, id, u.ID, u.Version)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = detailTemplate.Execute(w, v)
}

func (a *app) noticeImage(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method == http.MethodGet {
		var notice int
		var p photo
		err := a.db.QueryRow("SELECT comunicado,imagem,mime FROM comunicado_imagens WHERE id=?", r.URL.Query().Get("id")).Scan(&notice, &p.data, &p.mime)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ok, err := a.canReadNotice(u, notice)
		if err != nil {
			fail(w, err)
			return
		}
		if !ok {
			http.NotFound(w, r)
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
	ok, err := a.canReadNotice(u, id)
	if err != nil {
		fail(w, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	var author int
	if err = a.db.QueryRow("SELECT autor FROM comunicados WHERE id=?", id).Scan(&author); err != nil {
		fail(w, err)
		return
	}
	if u.ID != 0 && u.ID != author {
		http.Error(w, "Sem permissão", 403)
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
	if _, err = a.db.Exec("INSERT INTO comunicado_imagens(comunicado,imagem,mime) VALUES(?,?,?)", id, p.data, p.mime); err != nil {
		fail(w, err)
		return
	}
	http.Redirect(w, r, "/comunicados?id="+strconv.Itoa(id), 303)
}
