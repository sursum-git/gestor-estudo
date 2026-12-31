package main

import (
	"database/sql"
)

// Os dados pessoais da matéria são mantidos por criança. O catálogo é compartilhado
// apenas dentro da turma, turno e disciplina da matrícula ativa.
type subjectBNCCRecordV1 struct {
	ID   int64
	Code string
}
type subjectTaskV1 struct {
	ID                           int64
	Title, Kind, State, Deadline string
}
type catalogSubjectV1 struct {
	ID                      int64
	Name, Discipline, Shift string
}
type noticeRevisionV1 struct {
	ID            int64
	Created, Text string
}
type noticeTaskV1 struct {
	ID, EnrollmentID             int64
	Title, Kind, State, Deadline string
}
type noticeImageV1 struct{ ID int64 }

func (s serviceV1) notice(p *servicePrincipal, id int64) (noticeV1, error) {
	var out noticeV1
	u, err := p.resolveFor(s.app, "comunicados.detalhes")
	if err != nil {
		return out, err
	}
	if id < 1 {
		return out, invalidService("Comunicado inválido")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	ok, err := canReadNoticeDB(tx, u, int(id))
	if err != nil {
		return out, err
	}
	if !ok {
		return out, missingService()
	}
	var class sql.NullInt64
	err = tx.QueryRow(`SELECT id,escola,turma,autor,recebido_em,titulo,texto FROM comunicados WHERE id=?`, id).Scan(&out.ID, &out.SchoolID, &class, &out.AuthorID, &out.Received, &out.Title, &out.Text)
	if err != nil {
		return noticeV1{}, err
	}
	if class.Valid {
		out.ClassID = &class.Int64
	}
	if err = tx.Commit(); err != nil {
		return noticeV1{}, err
	}
	return out, nil
}

func (s serviceV1) subjectBNCC(p *servicePrincipal, childID, subjectID int64, page pageV1) ([]subjectBNCCRecordV1, error) {
	u, err := p.resolveFor(s.app, "materias.bncc")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 1 || subjectID < 1 {
		return nil, invalidService("Matéria inválida")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, formatID(childID)); err != nil {
		return nil, err
	}
	// A tabela não possui ID explícito; o rowid serve apenas de cursor interno.
	rs, err := tx.Query(`SELECT b.rowid,b.codigo FROM estudo_materia_bncc b JOIN estudo_materias t ON t.id=b.materia JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? AND t.id=? AND b.rowid>? ORDER BY b.rowid LIMIT ?`, childID, subjectID, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	out := []subjectBNCCRecordV1{}
	for rs.Next() {
		var x subjectBNCCRecordV1
		if err = rs.Scan(&x.ID, &x.Code); err != nil {
			rs.Close()
			return nil, err
		}
		out = append(out, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return nil, err
	}
	if err = rs.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s serviceV1) subjectTasks(p *servicePrincipal, childID, subjectID int64, page pageV1) ([]subjectTaskV1, error) {
	u, err := p.resolveFor(s.app, "materias.tarefas")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 1 || subjectID < 1 {
		return nil, invalidService("Matéria inválida")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, formatID(childID)); err != nil {
		return nil, err
	}
	rs, err := tx.Query(`SELECT i.id,i.titulo,i.tipo,i.estado,i.data FROM estudo_materia_tarefa x JOIN estudo_materias t ON t.id=x.materia JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula JOIN agenda i ON i.id=x.tarefa AND i.matricula=m.id AND i.materia=d.id WHERE m.filho=? AND t.id=? AND i.id>? ORDER BY i.id LIMIT ?`, childID, subjectID, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	out := []subjectTaskV1{}
	for rs.Next() {
		var x subjectTaskV1
		if err = rs.Scan(&x.ID, &x.Title, &x.Kind, &x.State, &x.Deadline); err != nil {
			rs.Close()
			return nil, err
		}
		out = append(out, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return nil, err
	}
	if err = rs.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s serviceV1) subjectCatalog(p *servicePrincipal, childID, disciplineID int64, page pageV1) ([]catalogSubjectV1, error) {
	u, err := p.resolveFor(s.app, "materias.catalogo")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 1 || disciplineID < 1 {
		return nil, invalidService("Disciplina inválida")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, formatID(childID)); err != nil {
		return nil, err
	}
	rs, err := tx.Query(`SELECT c.id,c.nome,c.disciplina,c.turno FROM estudo_catalogo_materias c JOIN matriculas m ON m.turma_id=c.turma AND coalesce(m.turno,'')=c.turno JOIN materias d ON d.matricula=m.id AND d.nome=c.disciplina COLLATE NOCASE WHERE m.filho=? AND m.estado='Ativa' AND d.id=? AND c.id>? ORDER BY c.id LIMIT ?`, childID, disciplineID, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	out := []catalogSubjectV1{}
	for rs.Next() {
		var x catalogSubjectV1
		if err = rs.Scan(&x.ID, &x.Name, &x.Discipline, &x.Shift); err != nil {
			rs.Close()
			return nil, err
		}
		out = append(out, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return nil, err
	}
	if err = rs.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

// noticePart executa a consulta no mesmo retrato que a verificação do público.
func noticePart[T any](s serviceV1, p *servicePrincipal, id int64, page pageV1, query string, private bool, scan func(*sql.Rows) (T, error)) ([]T, error) {
	u, err := p.resolveFor(s.app, "comunicados.detalhes")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if id < 1 {
		return nil, invalidService("Comunicado inválido")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ok, err := canReadNoticeDB(tx, u, int(id))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, missingService()
	}
	args := []any{id, page.AfterID}
	if private {
		args = append(args, u.ID, u.ID, u.Version)
	}
	args = append(args, page.Limit)
	rs, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	out := []T{}
	for rs.Next() {
		x, e := scan(rs)
		if e != nil {
			rs.Close()
			return nil, e
		}
		out = append(out, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return nil, err
	}
	if err = rs.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}
func (s serviceV1) noticeImages(p *servicePrincipal, id int64, page pageV1) ([]noticeImageV1, error) {
	return noticePart(s, p, id, page, `SELECT i.id FROM comunicado_imagens i WHERE i.comunicado=? AND i.id>? ORDER BY i.id LIMIT ?`, false, func(rs *sql.Rows) (noticeImageV1, error) { var x noticeImageV1; err := rs.Scan(&x.ID); return x, err })
}
func (s serviceV1) noticeRevisions(p *servicePrincipal, id int64, page pageV1) ([]noticeRevisionV1, error) {
	return noticePart(s, p, id, page, `SELECT r.id,r.criado_em,r.texto FROM comunicado_revisoes r WHERE r.comunicado=? AND r.id>? ORDER BY r.id LIMIT ?`, false, func(rs *sql.Rows) (noticeRevisionV1, error) {
		var x noticeRevisionV1
		err := rs.Scan(&x.ID, &x.Created, &x.Text)
		return x, err
	})
}
func (s serviceV1) noticeTasks(p *servicePrincipal, id int64, page pageV1) ([]noticeTaskV1, error) {
	return noticePart(s, p, id, page, `SELECT i.id,i.matricula,i.titulo,i.tipo,i.estado,i.data FROM comunicado_tarefas ct JOIN agenda i ON i.id=ct.agenda JOIN matriculas m ON m.id=i.matricula WHERE ct.comunicado=? AND i.id>? AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY i.id LIMIT ?`, true, func(rs *sql.Rows) (noticeTaskV1, error) {
		var x noticeTaskV1
		err := rs.Scan(&x.ID, &x.EnrollmentID, &x.Title, &x.Kind, &x.State, &x.Deadline)
		return x, err
	})
}
