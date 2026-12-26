package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const sharedAgendaSchema = `
CREATE TABLE IF NOT EXISTS turmas(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 escola INTEGER NOT NULL REFERENCES escolas(id),
 letivo INTEGER NOT NULL REFERENCES anos(id),
 nivel TEXT NOT NULL, nome TEXT NOT NULL,
 UNIQUE(escola,letivo,nivel,nome));
CREATE TABLE IF NOT EXISTS agenda_turma(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 turma INTEGER NOT NULL REFERENCES turmas(id), autor INTEGER NOT NULL,
 tipo TEXT NOT NULL, titulo TEXT NOT NULL, disciplina TEXT NOT NULL DEFAULT '', detalhes TEXT NOT NULL DEFAULT '',
 data TEXT NOT NULL, hora TEXT NOT NULL DEFAULT '', criado_em TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE IF NOT EXISTS agenda_turma_confirmacoes(
 item INTEGER NOT NULL REFERENCES agenda_turma(id) ON DELETE CASCADE,
 usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
 PRIMARY KEY(item,usuario));
CREATE TABLE IF NOT EXISTS agenda_turma_copias(
 item INTEGER NOT NULL REFERENCES agenda_turma(id) ON DELETE CASCADE,
 matricula INTEGER NOT NULL REFERENCES matriculas(id) ON DELETE CASCADE,
 agenda INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE,
 PRIMARY KEY(item,matricula));
CREATE TABLE IF NOT EXISTS turma_professor(
 usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
 turma INTEGER NOT NULL REFERENCES turmas(id) ON DELETE CASCADE,
 PRIMARY KEY(usuario,turma));
CREATE TABLE IF NOT EXISTS agenda_turma_sinalizacoes(
 id INTEGER PRIMARY KEY AUTOINCREMENT, item INTEGER NOT NULL REFERENCES agenda_turma(id) ON DELETE CASCADE,
 usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, motivo TEXT NOT NULL,
 estado TEXT NOT NULL DEFAULT 'Aberta', resolvida_por INTEGER, UNIQUE(item,usuario));
CREATE TABLE IF NOT EXISTS notificacoes(id INTEGER PRIMARY KEY, usuario INTEGER NOT NULL REFERENCES usuarios(id), turma INTEGER NOT NULL REFERENCES turmas(id), mensagem TEXT NOT NULL, lida INTEGER NOT NULL DEFAULT 0);
`

func migrateSharedAgenda(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var hasClassID bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('matriculas') WHERE name='turma_id')").Scan(&hasClassID); err != nil {
		return err
	}
	if _, err = tx.Exec(sharedAgendaSchema); err != nil {
		return err
	}
	if !hasClassID {
		if _, err = tx.Exec("ALTER TABLE matriculas ADD COLUMN turma_id INTEGER REFERENCES turmas(id)"); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT OR IGNORE INTO turmas(escola,letivo,nivel,nome)
 SELECT escola,letivo,nivel,trim(turma) FROM matriculas WHERE trim(turma)<>'';
 UPDATE matriculas SET turma_id=(SELECT t.id FROM turmas t WHERE t.escola=matriculas.escola AND t.letivo=matriculas.letivo AND t.nivel=matriculas.nivel AND t.nome=trim(matriculas.turma))
 WHERE turma_id IS NULL AND trim(turma)<>'';`); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) syncEnrollmentClass(enrollment string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var school, year, level, name string
	if err = tx.QueryRow("SELECT escola,letivo,nivel,trim(turma) FROM matriculas WHERE id=?", enrollment).Scan(&school, &year, &level, &name); err != nil {
		return err
	}
	if name == "" {
		_, err = tx.Exec("UPDATE matriculas SET turma_id=NULL WHERE id=?", enrollment)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err = tx.Exec("INSERT OR IGNORE INTO turmas(escola,letivo,nivel,nome) VALUES(?,?,?,?)", school, year, level, name); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE matriculas SET turma_id=(SELECT id FROM turmas WHERE escola=? AND letivo=? AND nivel=? AND nome=?) WHERE id=?`, school, year, level, name, enrollment)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type sharedItem struct {
	ID, Class, Author, Type, Title, Subject, Details, Date, Time, Confirmations string
	Confirmed                                                                   bool
	CanEdit                                                                     bool
	RawDate                                                                     string
	Reports                                                                     string
}

type sharedAgendaView struct {
	User          identity
	Classes       []row
	Class         string
	Items         []sharedItem
	Types         []string
	Error         string
	Enrollments   []row
	Notifications []row
}

func (a *app) sharedClasses(u identity) ([]row, error) {
	if u.ID == 0 {
		return a.list(`SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turmas t JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`)
	}
	if u.Role == "Professor particular" {
		return a.list(`SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turma_professor x JOIN turmas t ON t.id=x.turma JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo
 JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`, u.ID, u.Version)
	}
	if u.Role != "Responsável" {
		return nil, nil
	}
	return a.list(`SELECT DISTINCT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turmas t JOIN matriculas m ON m.turma_id=t.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo
 WHERE u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`, u.ID, u.Version)
}

func (a *app) sharedAgenda(w http.ResponseWriter, r *http.Request, u identity) {
	classes, err := a.sharedClasses(u)
	if err != nil {
		fail(w, err)
		return
	}
	if len(classes) == 0 {
		http.NotFound(w, r)
		return
	}
	class := r.URL.Query().Get("turma")
	if class == "" {
		class = classes[0].ID
	}
	allowed := false
	for _, c := range classes {
		if c.ID == class {
			allowed = true
		}
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	v := sharedAgendaView{User: u, Classes: classes, Class: class, Types: itemTypes}
	if u.ID != 0 {
		v.Notifications, err = a.list("SELECT id,mensagem FROM notificacoes WHERE usuario=? AND turma=? AND lida=0 ORDER BY id DESC", u.ID, class)
		if err != nil {
			fail(w, err)
			return
		}
	}
	v.Enrollments, err = a.sharedEnrollments(u, class)
	if err != nil {
		fail(w, err)
		return
	}
	if r.Method == http.MethodPost {
		if id := r.PostForm.Get("ler"); id != "" {
			_, err = a.db.Exec("UPDATE notificacoes SET lida=1 WHERE id=? AND usuario=? AND turma=?", id, u.ID, class)
			if err != nil {
				fail(w, err)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, 303)
			return
		}
		if r.PostForm.Get("editar") != "" {
			item, e := sharedNumber(r.PostForm.Get("editar"))
			if e != nil {
				http.NotFound(w, r)
				return
			}
			var author int
			e = a.db.QueryRow("SELECT autor FROM agenda_turma WHERE id=? AND turma=?", item, class).Scan(&author)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			if u.ID != 0 && author != u.ID {
				http.Error(w, "Sem permissão para editar este item.", 403)
				return
			}
			kind, title, date := strings.TrimSpace(r.PostForm.Get("tipo")), strings.TrimSpace(r.PostForm.Get("titulo")), strings.TrimSpace(r.PostForm.Get("data"))
			if msg := validateSharedItem(kind, title, strings.TrimSpace(r.PostForm.Get("disciplina")), strings.TrimSpace(r.PostForm.Get("detalhes")), date, strings.TrimSpace(r.PostForm.Get("hora"))); msg != "" {
				v.Error = msg
			} else {
				tx, txErr := a.db.Begin()
				if txErr != nil {
					fail(w, txErr)
					return
				}
				defer tx.Rollback()
				_, e = tx.Exec("UPDATE agenda_turma SET tipo=?,titulo=?,disciplina=?,detalhes=?,data=?,hora=? WHERE id=? AND turma=?", kind, title, strings.TrimSpace(r.PostForm.Get("disciplina")), strings.TrimSpace(r.PostForm.Get("detalhes")), date, strings.TrimSpace(r.PostForm.Get("hora")), item, class)
				if e != nil {
					fail(w, e)
					return
				}
				if e = notifyClass(tx, class, u.ID, "Item alterado: "+title); e != nil {
					fail(w, e)
					return
				}
				if e = tx.Commit(); e != nil {
					fail(w, e)
					return
				}
				http.Redirect(w, r, "/compartilhado?turma="+class, 303)
				return
			}
		}
		if r.PostForm.Get("sinalizar") != "" {
			item, e := sharedNumber(r.PostForm.Get("sinalizar"))
			reason := strings.TrimSpace(r.PostForm.Get("motivo"))
			if e != nil || u.ID == 0 || u.Role != "Responsável" || reason == "" || len(reason) > 4000 {
				http.Error(w, "Sinalização inválida.", 400)
				return
			}
			result, e := a.db.Exec("INSERT OR IGNORE INTO agenda_turma_sinalizacoes(item,usuario,motivo) SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)", item, u.ID, reason, item, class)
			if e != nil {
				fail(w, e)
				return
			}
			n, _ := result.RowsAffected()
			if n == 0 {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, 303)
			return
		}
		if r.PostForm.Get("resolver") != "" {
			item, e := sharedNumber(r.PostForm.Get("resolver"))
			if e != nil || u.ID != 0 {
				http.Error(w, "Sem permissão.", 403)
				return
			}
			_, e = a.db.Exec("UPDATE agenda_turma_sinalizacoes SET estado='Resolvida',resolvida_por=0 WHERE item=? AND EXISTS (SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)", item, item, class)
			if e != nil {
				fail(w, e)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, 303)
			return
		}
		if r.PostForm.Get("confirmar") != "" {
			if u.ID == 0 || u.Role != "Responsável" {
				http.Error(w, "Acesso somente para consulta.", http.StatusForbidden)
				return
			}
			item, itemErr := sharedNumber(r.PostForm.Get("confirmar"))
			if itemErr != nil {
				http.NotFound(w, r)
				return
			}
			result, confirmErr := a.db.Exec(`INSERT OR IGNORE INTO agenda_turma_confirmacoes(item,usuario)
 SELECT ?,? WHERE EXISTS(SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)`, item, u.ID, item, class)
			if confirmErr != nil {
				fail(w, confirmErr)
				return
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				var exists bool
				if confirmErr = a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM agenda_turma_confirmacoes WHERE item=? AND usuario=?)", item, u.ID).Scan(&exists); confirmErr != nil || !exists {
					http.NotFound(w, r)
					return
				}
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
			return
		}
		if r.PostForm.Get("copiar") != "" {
			if u.ID == 0 || u.Role != "Responsável" {
				http.Error(w, "Acesso somente para consulta.", http.StatusForbidden)
				return
			}
			item, itemErr := sharedNumber(r.PostForm.Get("copiar"))
			enrollment, enrollmentErr := sharedNumber(r.PostForm.Get("matricula"))
			if itemErr != nil || enrollmentErr != nil || a.copySharedItem(u, class, item, enrollment) != nil {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
			return
		}
		if u.ID != 0 && u.Role != "Responsável" && u.Role != "Professor particular" {
			http.Error(w, "Acesso somente para consulta.", http.StatusForbidden)
			return
		}
		kind := strings.TrimSpace(r.PostForm.Get("tipo"))
		title := strings.TrimSpace(r.PostForm.Get("titulo"))
		subject := strings.TrimSpace(r.PostForm.Get("disciplina"))
		details := strings.TrimSpace(r.PostForm.Get("detalhes"))
		date := strings.TrimSpace(r.PostForm.Get("data"))
		hour := strings.TrimSpace(r.PostForm.Get("hora"))
		v.Error = validateSharedItem(kind, title, subject, details, date, hour)
		if v.Error == "" {
			tx, txErr := a.db.Begin()
			if txErr != nil {
				fail(w, txErr)
				return
			}
			defer tx.Rollback()
			_, err = tx.Exec(`INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora)
 VALUES(?,?,?,?,?,?,?,?)`, class, u.ID, kind, title, subject, details, date, hour)
			if err != nil {
				fail(w, err)
				return
			}
			if err = notifyClass(tx, class, u.ID, "Novo item: "+title); err != nil {
				fail(w, err)
				return
			}
			if err = tx.Commit(); err != nil {
				fail(w, err)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
			return
		}
	}
	rows, err := a.db.Query(`SELECT i.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome,
 CASE WHEN i.autor=0 THEN 'Administração' WHEN u.perfil='Professor particular' THEN 'Professora: ' || u.login ELSE 'Responsável: ' || u.login END,i.tipo,i.titulo,i.disciplina,i.detalhes,
 strftime('%d/%m/%Y',i.data),i.hora,CAST((SELECT count(*) FROM agenda_turma_confirmacoes c WHERE c.item=i.id) AS TEXT),
 EXISTS(SELECT 1 FROM agenda_turma_confirmacoes c WHERE c.item=i.id AND c.usuario=?), i.autor, i.data,
 coalesce((SELECT group_concat(motivo, ' · ') FROM agenda_turma_sinalizacoes s WHERE s.item=i.id AND s.estado='Aberta'),'')
 FROM agenda_turma i JOIN turmas t ON t.id=i.turma JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo
 LEFT JOIN usuarios u ON u.id=i.autor WHERE i.turma=? ORDER BY i.data DESC,i.hora DESC,i.id DESC`, u.ID, class)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var i sharedItem
		var author int
		if err = rows.Scan(&i.ID, &i.Class, &i.Author, &i.Type, &i.Title, &i.Subject, &i.Details, &i.Date, &i.Time, &i.Confirmations, &i.Confirmed, &author, &i.RawDate, &i.Reports); err != nil {
			fail(w, err)
			return
		}
		i.CanEdit = u.ID == 0 || u.ID == author
		v.Items = append(v.Items, i)
	}
	if err = rows.Err(); err != nil {
		fail(w, err)
		return
	}
	render(w, view{Title: "Agenda compartilhada", Shared: &v})
}

func notifyClass(tx *sql.Tx, class string, author int, message string) error {
	_, err := tx.Exec(`INSERT INTO notificacoes(usuario,turma,mensagem)
 SELECT DISTINCT u.id,?,? FROM usuarios u JOIN acessos x ON x.usuario=u.id JOIN matriculas m ON m.filho=x.filho
 WHERE u.ativo=1 AND u.perfil='Responsável' AND u.id<>? AND m.turma_id=? AND m.estado='Ativa'`, class, message, author, class)
	return err
}

func (a *app) sharedEnrollments(u identity, class string) ([]row, error) {
	if u.ID == 0 {
		return a.list(`SELECT m.id,f.nome || ' · ' || m.nivel || CASE WHEN m.turma<>'' THEN ' · Turma ' || m.turma ELSE '' END
 FROM matriculas m JOIN filhos f ON f.id=m.filho WHERE m.turma_id=? ORDER BY f.nome`, class)
	}
	return a.list(`SELECT DISTINCT m.id,f.nome || ' · ' || m.nivel || CASE WHEN m.turma<>'' THEN ' · Turma ' || m.turma ELSE '' END
 FROM matriculas m JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario
 WHERE m.turma_id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY f.nome`, class, u.ID, u.Version)
}

func sharedNumber(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, strconv.ErrSyntax
	}
	return id, nil
}

func (a *app) copySharedItem(u identity, class string, item, enrollment int64) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var allowed bool
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 WHERE m.id=? AND m.turma_id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa')`, enrollment, class, u.ID, u.Version).Scan(&allowed)
	if err != nil || !allowed {
		return sql.ErrNoRows
	}
	var already bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM agenda_turma_copias WHERE item=? AND matricula=?)", item, enrollment).Scan(&already); err != nil || already {
		return err
	}
	var kind, title, subject, details, date, hour string
	if err = tx.QueryRow("SELECT tipo,titulo,disciplina,detalhes,data,hora FROM agenda_turma WHERE id=? AND turma=?", item, class).Scan(&kind, &title, &subject, &details, &date, &hour); err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR IGNORE INTO dias(matricula,data) VALUES(?,?)", enrollment, date)
	if err != nil {
		return err
	}
	var day int64
	if err = tx.QueryRow("SELECT id FROM dias WHERE matricula=? AND data=?", enrollment, date).Scan(&day); err != nil {
		return err
	}
	var matter sql.NullInt64
	err = tx.QueryRow("SELECT id FROM materias WHERE matricula=? AND nome=? COLLATE NOCASE", enrollment, subject).Scan(&matter)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == sql.ErrNoRows && subject != "" {
		if details != "" {
			details = "Disciplina: " + subject + "\n" + details
		} else {
			details = "Disciplina: " + subject
		}
	}
	state := "Pendente"
	if kind == "Recado" || kind == "Autorização ou documento" {
		state = "Ciente"
	}
	result, err := tx.Exec(`INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado)
 VALUES(?,?,?,?,?,?,?,?,?)`, enrollment, day, matter, kind, title, details, date, hour, state)
	if err != nil {
		return err
	}
	agenda, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO agenda_turma_copias(item,matricula,agenda) VALUES(?,?,?)", item, enrollment, agenda); err != nil {
		return err
	}
	return tx.Commit()
}

func validateSharedItem(kind, title, subject, details, date, hour string) string {
	if !contains(itemTypes, kind) {
		return "Escolha o tipo do item."
	}
	if title == "" || len(title) > 4000 || len(subject) > 4000 || len(details) > 4000 {
		return "Confira o título e os detalhes do item."
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "Confira a data do item."
	}
	if hour != "" {
		parsed, err := time.Parse("15:04", hour)
		if err != nil || parsed.Format("15:04") != hour {
			return "Confira o horário do item."
		}
	}
	return ""
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
