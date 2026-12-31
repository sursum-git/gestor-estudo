package main

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// updateNotice preserva o histórico e confere a autorização no próprio serviço.
func (a *app) updateNotice(u identity, id int, text string) error {
	allowed, err := a.canReadNotice(u, id)
	if err != nil {
		return err
	}
	if !allowed {
		return missingService()
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 4000 {
		return invalidService("Texto inválido")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	allowed, err = canReadNoticeDB(tx, u, id)
	if err != nil {
		return err
	}
	if !allowed {
		return missingService()
	}
	var old string
	var author int
	if err = tx.QueryRow(`SELECT texto,autor FROM comunicados WHERE id=?`, id).Scan(&old, &author); err == sql.ErrNoRows {
		return missingService()
	} else if err != nil {
		return err
	}
	if u.ID != 0 && u.ID != author {
		return &serviceError{403, "Sem permissão"}
	}
	if _, err = tx.Exec(`INSERT INTO comunicado_revisoes(comunicado,texto,autor) VALUES(?,?,?)`, id, old, u.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE comunicados SET texto=? WHERE id=?`, text, id); err != nil {
		return err
	}
	return tx.Commit()
}

// noticeTask é a entrada de domínio, sem depender de um formulário ou sessão web.
type noticeTask struct{ Enrollment, Day, Deadline, Title, Kind, Details string }

type noticeCommand struct{ Enrollment, TeacherClass, Scope, Date, Title, Text string }

func (a *app) createNotice(u identity, c noticeCommand) error {
	c.Date, c.Title, c.Text = strings.TrimSpace(c.Date), strings.TrimSpace(c.Title), strings.TrimSpace(c.Text)
	if _, err := time.Parse(time.DateOnly, c.Date); err != nil || c.Title == "" || len(c.Title) > 500 || len(c.Text) > 4000 || (c.Scope != "turma" && c.Scope != "escola") {
		return invalidService("Confira o título, a data e o público.")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var school int
	var class sql.NullInt64
	switch {
	case u.ID == 0:
		err = tx.QueryRow(`SELECT escola,turma_id FROM matriculas WHERE id=?`, c.Enrollment).Scan(&school, &class)
	case u.Role == "Responsável":
		err = tx.QueryRow(`SELECT m.escola,m.turma_id FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.id=? AND m.estado='Ativa' AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável'`, c.Enrollment, u.ID, u.Version).Scan(&school, &class)
	case u.Role == "Professor particular":
		err = tx.QueryRow(`SELECT t.escola,t.id FROM turmas t JOIN turma_professor x ON x.turma=t.id JOIN usuarios u ON u.id=x.usuario WHERE t.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Professor particular'`, c.TeacherClass, u.ID, u.Version).Scan(&school, &class)
	default:
		return missingService()
	}
	if err == sql.ErrNoRows {
		return missingService()
	}
	if err != nil {
		return err
	}
	if c.Scope == "turma" && !class.Valid {
		return invalidService("A matrícula precisa ter uma turma.")
	}
	var audience any
	if c.Scope == "turma" {
		audience = class.Int64
	}
	if _, err = tx.Exec(`INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(?,?,?,?,?,?)`, school, audience, c.Date, c.Title, c.Text, u.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) createNoticeTask(u identity, id int, input noticeTask) error {
	allowed, err := a.canReadNotice(u, id)
	if err != nil {
		return err
	}
	if !allowed {
		return missingService()
	}
	day, due, title, details := strings.TrimSpace(input.Day), strings.TrimSpace(input.Deadline), strings.TrimSpace(input.Title), strings.TrimSpace(input.Details)
	if _, e := time.Parse(time.DateOnly, day); e != nil || title == "" || len(title) > 500 || len(details) > 4000 || !contains(itemTypes, input.Kind) {
		return invalidService("Dados inválidos")
	}
	if due != "" {
		if _, e := time.Parse(time.DateOnly, due); e != nil {
			return invalidService("Prazo inválido")
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var permitted bool
	if u.ID == 0 {
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas m JOIN comunicados c ON c.escola=m.escola WHERE c.id=? AND m.id=? AND m.estado='Ativa' AND (c.turma IS NULL OR c.turma=m.turma_id))`, id, input.Enrollment).Scan(&permitted)
	} else {
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas m JOIN comunicados c ON c.escola=m.escola JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE c.id=? AND m.id=? AND m.estado='Ativa' AND (c.turma IS NULL OR c.turma=m.turma_id) AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')`, id, input.Enrollment, u.ID, u.Version).Scan(&permitted)
	}
	if err != nil {
		return err
	}
	if !permitted {
		return missingService()
	}
	if _, err = tx.Exec(`INSERT OR IGNORE INTO dias(matricula,data) VALUES(?,?)`, input.Enrollment, day); err != nil {
		return err
	}
	var dayID int
	if err = tx.QueryRow(`SELECT id FROM dias WHERE matricula=? AND data=?`, input.Enrollment, day).Scan(&dayID); err != nil {
		return err
	}
	v := recordCommand{Values: map[string]string{"dia_id": strconv.Itoa(dayID), "materia": "", "tipo": input.Kind, "titulo": title, "detalhes": details, "data": due, "hora": "", "estado": "Pendente"}}
	message, err := saveAgenda(tx, agenda, &v)
	if err != nil {
		return err
	}
	if message != "" {
		return invalidService(message)
	}
	if _, err = tx.Exec(`INSERT INTO comunicado_tarefas(comunicado,agenda) VALUES(?,?)`, id, v.ID); err != nil {
		return err
	}
	return tx.Commit()
}
