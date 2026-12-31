package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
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
	v.Notifications, err = a.listSharedNotifications(u, class)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Enrollments, err = a.sharedEnrollments(u, class)
	if err != nil {
		fail(w, err)
		return
	}
	if r.Method == http.MethodPost {
		if id := r.PostForm.Get("ler"); id != "" {
			if err = a.applySharedAction(u, class, "ler", id, ""); err != nil {
				respondServiceError(w, r, err)
				return
			}
			http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
			return
		}
		if r.PostForm.Get("editar") != "" {
			item, e := sharedNumber(r.PostForm.Get("editar"))
			if e != nil {
				http.NotFound(w, r)
				return
			}
			c := sharedCommandFromForm(class, r.PostForm)
			c.Item = item
			err = a.saveSharedItem(u, c)
			if err == nil {
				http.Redirect(w, r, "/compartilhado?turma="+class, 303)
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
		for _, action := range []string{"sinalizar", "resolver", "confirmar", "copiar"} {
			if id := r.PostForm.Get(action); id != "" {
				detail := ""
				if action == "sinalizar" {
					detail = r.PostForm.Get("motivo")
				}
				if action == "copiar" {
					detail = r.PostForm.Get("matricula")
				}
				if err = a.applySharedAction(u, class, action, id, detail); err != nil {
					respondServiceError(w, r, err)
					return
				}
				http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
				return
			}
		}
		if v.Error == "" {
			err = a.saveSharedItem(u, sharedCommandFromForm(class, r.PostForm))
			if err == nil {
				http.Redirect(w, r, "/compartilhado?turma="+class, http.StatusSeeOther)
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
	}
	v.Items, err = a.listSharedItems(u, class)
	if err != nil {
		respondServiceError(w, r, err)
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

func sharedNumber(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, strconv.ErrSyntax
	}
	return id, nil
}

func (a *app) copySharedItem(u identity, class string, item, enrollment int64) error {
	if u.ID == 0 || u.Role != "Responsável" {
		return sql.ErrNoRows
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = copySharedItemDB(tx, u, class, item, enrollment); err != nil {
		return err
	}
	return tx.Commit()
}

func copySharedItemDB(tx *sql.Tx, u identity, class string, item, enrollment int64) error {
	if u.ID == 0 || u.Role != "Responsável" {
		return sql.ErrNoRows
	}
	var allowed bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 WHERE m.id=? AND m.turma_id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND m.estado='Ativa')`, enrollment, class, u.ID, u.Version).Scan(&allowed)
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
	return nil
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
