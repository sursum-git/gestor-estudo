package main

import (
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const calendarSchema = `
CREATE TABLE IF NOT EXISTS calendario_escola(escola INTEGER NOT NULL REFERENCES escolas(id) ON DELETE CASCADE,data TEXT NOT NULL,tipo TEXT NOT NULL CHECK(tipo IN ('Letivo','Não letivo')),descricao TEXT NOT NULL DEFAULT '',PRIMARY KEY(escola,data));
CREATE TABLE IF NOT EXISTS calendario_curso(curso INTEGER NOT NULL REFERENCES cursos(id) ON DELETE CASCADE,data TEXT NOT NULL,tipo TEXT NOT NULL CHECK(tipo IN ('Letivo','Não letivo')),descricao TEXT NOT NULL DEFAULT '',PRIMARY KEY(curso,data));
CREATE TABLE IF NOT EXISTS calendario_matricula(matricula INTEGER NOT NULL REFERENCES matriculas(id) ON DELETE CASCADE,data TEXT NOT NULL,tipo TEXT NOT NULL CHECK(tipo IN ('Letivo','Não letivo')),descricao TEXT NOT NULL DEFAULT '',PRIMARY KEY(matricula,data));
CREATE TABLE IF NOT EXISTS calendario_pessoal(matricula INTEGER NOT NULL REFERENCES matriculas(id) ON DELETE CASCADE,data TEXT NOT NULL,tipo TEXT NOT NULL CHECK(tipo IN ('Compromisso pessoal','Ausência')),descricao TEXT NOT NULL DEFAULT '',PRIMARY KEY(matricula,data));`

type calendarCommand struct {
	Scope, Target, Date, Kind, Description string
	Remove                                 bool
}

func (a *app) saveCalendar(u identity, c calendarCommand) error {
	c.Description = strings.TrimSpace(c.Description)
	d, e := time.Parse(time.DateOnly, c.Date)
	if e != nil || d.Format(time.DateOnly) != c.Date || len(c.Description) > 500 {
		return invalidService("Confira a data e a descrição.")
	}
	id, e := strconv.ParseInt(c.Target, 10, 64)
	if e != nil || id < 1 {
		return invalidService("Escolha uma escola ou matrícula.")
	}
	if c.Scope != "escola" && c.Scope != "curso" && c.Scope != "matricula" && c.Scope != "pessoal" {
		return invalidService("Escolha o alcance do calendário.")
	}
	if !c.Remove && ((c.Scope == "pessoal" && c.Kind != "Compromisso pessoal" && c.Kind != "Ausência") || (c.Scope != "pessoal" && c.Kind != "Letivo" && c.Kind != "Não letivo")) {
		return invalidService("Escolha o tipo de dia.")
	}
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = authorizeKnownUserDB(tx, u); e != nil {
		return e
	}
	if c.Scope == "escola" {
		if u.ID != 0 || u.Role != "Administrador" {
			return &serviceError{403, "Somente o administrador altera o calendário geral da escola."}
		}
		var exists bool
		if e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM escolas WHERE id=?)`, id).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return missingService()
		}
		if c.Remove {
			_, e = tx.Exec(`DELETE FROM calendario_escola WHERE escola=? AND data=?`, id, c.Date)
		} else {
			_, e = tx.Exec(`INSERT INTO calendario_escola(escola,data,tipo,descricao) VALUES(?,?,?,?) ON CONFLICT(escola,data) DO UPDATE SET tipo=excluded.tipo,descricao=excluded.descricao`, id, c.Date, c.Kind, c.Description)
		}
	} else if c.Scope == "curso" {
		if u.ID != 0 || u.Role != "Administrador" {
			return &serviceError{403, "Somente o administrador altera o calendário do curso."}
		}
		var exists bool
		if e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM cursos WHERE id=?)`, id).Scan(&exists); e != nil {
			return e
		}
		if !exists {
			return missingService()
		}
		if c.Remove {
			_, e = tx.Exec(`DELETE FROM calendario_curso WHERE curso=? AND data=?`, id, c.Date)
		} else {
			_, e = tx.Exec(`INSERT INTO calendario_curso(curso,data,tipo,descricao) VALUES(?,?,?,?) ON CONFLICT(curso,data) DO UPDATE SET tipo=excluded.tipo,descricao=excluded.descricao`, id, c.Date, c.Kind, c.Description)
		}
	} else {
		var allowed bool
		if u.ID == 0 {
			e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas WHERE id=?)`, id).Scan(&allowed)
		} else if u.Role == "Responsável" {
			e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')`, id, u.ID, u.Version).Scan(&allowed)
		}
		if e != nil {
			return e
		}
		if !allowed {
			return missingService()
		}
		if c.Scope == "pessoal" {
			if c.Remove {
				_, e = tx.Exec(`DELETE FROM calendario_pessoal WHERE matricula=? AND data=?`, id, c.Date)
			} else {
				_, e = tx.Exec(`INSERT INTO calendario_pessoal(matricula,data,tipo,descricao) VALUES(?,?,?,?) ON CONFLICT(matricula,data) DO UPDATE SET tipo=excluded.tipo,descricao=excluded.descricao`, id, c.Date, c.Kind, c.Description)
			}
		} else if c.Remove {
			_, e = tx.Exec(`DELETE FROM calendario_matricula WHERE matricula=? AND data=?`, id, c.Date)
		} else {
			_, e = tx.Exec(`INSERT INTO calendario_matricula(matricula,data,tipo,descricao) VALUES(?,?,?,?) ON CONFLICT(matricula,data) DO UPDATE SET tipo=excluded.tipo,descricao=excluded.descricao`, id, c.Date, c.Kind, c.Description)
		}
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Sem entrada explícita, o calendário não afirma que a data é letiva.
func calendarStatusDB(db recordDB, enrollment int, date string) (string, error) {
	var value string
	err := db.QueryRow(`SELECT coalesce((SELECT tipo FROM calendario_matricula WHERE matricula=m.id AND data=?),(SELECT tipo FROM calendario_curso WHERE curso=m.curso AND data=?),(SELECT tipo FROM calendario_escola WHERE escola=m.escola AND data=?),'') FROM matriculas m WHERE m.id=?`, date, date, date, enrollment).Scan(&value)
	if err == sql.ErrNoRows {
		return "", missingService()
	}
	return value, err
}

type calendarView struct {
	User                                   identity
	Schools, Courses, Enrollments, Entries []row
	Error                                  string
}

var calendarTemplate = template.Must(template.New("calendario").Parse(`<!doctype html><html lang="pt-br"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Calendário letivo</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="planning"><header><h1>Calendário letivo</h1><a href="/">Voltar ao início</a></header><p>As datas do curso prevalecem sobre as da escola. Exceções letivas de matrícula cadastradas na versão anterior continuam prevalecendo. Compromissos e ausências individuais são privados e não alteram a data de aula. Datas sem registro ficam não informadas.</p>{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}
{{if eq .User.ID 0}}<section class="box"><h2>Calendário geral da escola</h2><form method="post"><input type="hidden" name="alcance" value="escola"><label>Escola<select name="alvo" required><option value="">Selecione</option>{{range .Schools}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label><label>Data<input type="date" name="data" required></label><label>Tipo<select name="tipo"><option>Letivo</option><option>Não letivo</option></select></label><label>Descrição<input name="descricao" maxlength="500"></label><button name="acao" value="salvar">Salvar data da escola</button></form></section>{{end}}
{{if eq .User.ID 0}}<section class="box"><h2>Calendário do curso</h2><p>Cadastre o curso e vincule-o às matrículas para compartilhar suas datas.</p><form method="post"><input type="hidden" name="alcance" value="curso"><label>Curso<select name="alvo" required><option value="">Selecione</option>{{range .Courses}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label><label>Data<input type="date" name="data" required></label><label>Tipo<select name="tipo"><option>Letivo</option><option>Não letivo</option></select></label><label>Descrição<input name="descricao" maxlength="500"></label><button name="acao" value="salvar">Salvar data do curso</button></form></section>{{end}}
<section class="box"><h2>Compromisso ou ausência individual</h2><p>Exemplos: consulta ou ausência programada. Esse registro não altera o calendário da escola nem a data de entrega das tarefas. Há um registro individual por matrícula e data; salvar novamente substitui o anterior.</p><form method="post"><input type="hidden" name="alcance" value="pessoal"><label>Matrícula<select name="alvo" required><option value="">Selecione</option>{{range .Enrollments}}<option value="{{.ID}}">{{index .Cells 0}}</option>{{end}}</select></label><label>Data<input type="date" name="data" required></label><label>Tipo<select name="tipo"><option>Compromisso pessoal</option><option>Ausência</option></select></label><label>Descrição<input name="descricao" maxlength="500"></label><button name="acao" value="salvar">Salvar compromisso</button></form></section>
<section class="box"><h2>Datas cadastradas</h2>{{range .Entries}}<article><p>{{index .Cells 0}} · {{index .Cells 1}} · {{index .Cells 2}} · {{index .Cells 3}}</p>{{if eq (index .Cells 4) "1"}}<form method="post"><input type="hidden" name="alcance" value="{{index .Cells 5}}"><input type="hidden" name="alvo" value="{{index .Cells 6}}"><input type="hidden" name="data" value="{{index .Cells 0}}"><button name="acao" value="remover">Remover data</button></form>{{end}}</article>{{else}}<p>Nenhuma data cadastrada.</p>{{end}}</section></main></body></html>`))

func (a *app) calendar(w http.ResponseWriter, r *http.Request, u identity) {
	if err := a.authorizeResponsible(u); err != nil {
		respondServiceError(w, r, err)
		return
	}
	v := calendarView{User: u}
	if r.Method == "POST" {
		action := r.FormValue("acao")
		if action != "salvar" && action != "remover" {
			respondServiceError(w, r, invalidService("Ação inválida."))
			return
		}
		err := a.saveCalendar(u, calendarCommand{Scope: r.FormValue("alcance"), Target: r.FormValue("alvo"), Date: r.FormValue("data"), Kind: r.FormValue("tipo"), Description: r.FormValue("descricao"), Remove: action == "remover"})
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		http.Redirect(w, r, "/calendario", http.StatusSeeOther)
		return
	}
	var err error
	if u.ID == 0 {
		v.Schools, err = a.list(`SELECT id,nome FROM escolas ORDER BY nome`)
		if err == nil {
			v.Courses, err = a.list(`SELECT c.id,c.nome || ' · ' || e.nome FROM cursos c JOIN escolas e ON e.id=c.escola ORDER BY e.nome,c.nome`)
		}
		if err == nil {
			v.Enrollments, err = a.list(`SELECT id,descricao FROM vinculos ORDER BY descricao`)
		}
		if err == nil {
			v.Entries, err = a.list(`SELECT c.data,c.data,'Escola: ' || e.nome,c.tipo,c.descricao,'1','escola',CAST(e.id AS TEXT) FROM calendario_escola c JOIN escolas e ON e.id=c.escola UNION ALL SELECT x.data,x.data,'Curso: ' || c.nome || ' · ' || e.nome,x.tipo,x.descricao,'1','curso',CAST(c.id AS TEXT) FROM calendario_curso x JOIN cursos c ON c.id=x.curso JOIN escolas e ON e.id=c.escola UNION ALL SELECT c.data,c.data,'Exceção letiva anterior: ' || v.descricao,c.tipo,c.descricao,'1','matricula',CAST(m.id AS TEXT) FROM calendario_matricula c JOIN matriculas m ON m.id=c.matricula JOIN vinculos v ON v.id=m.id UNION ALL SELECT c.data,c.data,'Individual: ' || v.descricao,c.tipo,c.descricao,'1','pessoal',CAST(m.id AS TEXT) FROM calendario_pessoal c JOIN matriculas m ON m.id=c.matricula JOIN vinculos v ON v.id=m.id ORDER BY 1`)
		}
	} else {
		v.Enrollments, err = a.list(`SELECT DISTINCT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' ORDER BY v.descricao`, u.ID, u.Version)
		if err == nil {
			v.Entries, err = a.list(`SELECT DISTINCT c.data,c.data,'Escola: ' || e.nome,c.tipo,c.descricao,'0','escola',CAST(e.id AS TEXT) FROM calendario_escola c JOIN escolas e ON e.id=c.escola JOIN matriculas m ON m.escola=e.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' UNION ALL SELECT DISTINCT c.data,c.data,'Curso: ' || k.nome || ' · ' || e.nome,c.tipo,c.descricao,'0','curso',CAST(k.id AS TEXT) FROM calendario_curso c JOIN cursos k ON k.id=c.curso JOIN escolas e ON e.id=k.escola JOIN matriculas m ON m.curso=k.id AND m.escola=k.escola JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' UNION ALL SELECT c.data,c.data,'Exceção letiva anterior: ' || v.descricao,c.tipo,c.descricao,'1','matricula',CAST(m.id AS TEXT) FROM calendario_matricula c JOIN matriculas m ON m.id=c.matricula JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' UNION ALL SELECT c.data,c.data,'Individual: ' || v.descricao,c.tipo,c.descricao,'1','pessoal',CAST(m.id AS TEXT) FROM calendario_pessoal c JOIN matriculas m ON m.id=c.matricula JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' ORDER BY 1`, u.ID, u.Version, u.ID, u.Version, u.ID, u.Version, u.ID, u.Version)
		}
	}
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = calendarTemplate.Execute(w, v)
}
