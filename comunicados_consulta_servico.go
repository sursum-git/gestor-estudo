package main

import (
	"database/sql"
	"strconv"
)

func (a *app) noticeAudienceOptions(u identity) ([]row, []row, error) {
	if err := a.authorizeKnownUser(u); err != nil {
		return nil, nil, err
	}
	if u.ID == 0 {
		rows, err := a.list(`SELECT id,descricao FROM vinculos ORDER BY descricao`)
		return rows, nil, err
	}
	if u.Role == "Responsável" {
		rows, err := a.list(`SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY v.descricao`, u.ID, u.Version)
		return rows, nil, err
	}
	classes, err := a.sharedClasses(u)
	return nil, classes, err
}

func (a *app) listNotices(u identity) ([]row, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := authorizeKnownUserDB(tx, u); err != nil {
		return nil, err
	}
	candidates, err := listFrom(tx, `SELECT c.id,c.titulo,c.recebido_em,e.nome || CASE WHEN c.turma IS NULL THEN ' · Escola' ELSE ' · Turma ' || t.nome END,c.texto FROM comunicados c JOIN escolas e ON e.id=c.escola LEFT JOIN turmas t ON t.id=c.turma ORDER BY c.recebido_em DESC,c.id DESC`)
	if err != nil {
		return nil, err
	}
	var result []row
	for _, item := range candidates {
		id, e := strconv.Atoi(item.ID)
		if e != nil {
			return nil, e
		}
		ok, e := canReadNoticeDB(tx, u, id)
		if e != nil {
			return nil, e
		}
		if ok {
			result = append(result, item)
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (a *app) getNoticeDetail(u identity, id int) (noticeDetail, error) {
	var v noticeDetail
	tx, err := a.db.Begin()
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	if err := authorizeKnownUserDB(tx, u); err != nil {
		return v, err
	}
	ok, err := canReadNoticeDB(tx, u, id)
	if err != nil {
		return v, err
	}
	if !ok {
		return v, missingService()
	}
	var author, school int
	var class sql.NullInt64
	err = tx.QueryRow(`SELECT c.id,c.titulo,c.texto,c.recebido_em,c.autor,c.escola,c.turma,e.nome || CASE WHEN c.turma IS NULL THEN ' · Escola' ELSE ' · Turma ' || t.nome END FROM comunicados c JOIN escolas e ON e.id=c.escola LEFT JOIN turmas t ON t.id=c.turma WHERE c.id=?`, id).Scan(&v.ID, &v.Title, &v.Text, &v.Received, &author, &school, &class, &v.Audience)
	if err != nil {
		return v, err
	}
	v.CanEdit = u.ID == 0 || u.ID == author
	v.Types = itemTypes
	if u.ID == 0 {
		v.Enrollments, err = listFrom(tx, `SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id WHERE m.escola=? AND (? IS NULL OR m.turma_id=?) AND m.estado='Ativa'`, school, class, class)
	} else if u.Role == "Responsável" {
		v.Enrollments, err = listFrom(tx, `SELECT m.id,v.descricao FROM matriculas m JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.escola=? AND (? IS NULL OR m.turma_id=?) AND m.estado='Ativa' AND u.id=? AND u.versao=? AND u.ativo=1`, school, class, class, u.ID, u.Version)
	}
	if err != nil {
		return v, err
	}
	v.Images, err = listFrom(tx, `SELECT id FROM comunicado_imagens WHERE comunicado=? ORDER BY id`, id)
	if err != nil {
		return v, err
	}
	v.History, err = listFrom(tx, `SELECT id,criado_em,texto FROM comunicado_revisoes WHERE comunicado=? ORDER BY id DESC`, id)
	if err != nil {
		return v, err
	}
	if u.ID == 0 {
		v.Tasks, err = listFrom(tx, `SELECT i.id,i.titulo,v.descricao FROM comunicado_tarefas ct JOIN agenda i ON i.id=ct.agenda JOIN vinculos v ON v.id=i.matricula WHERE ct.comunicado=?`, id)
	} else {
		v.Tasks, err = listFrom(tx, `SELECT DISTINCT i.id,i.titulo,v.descricao FROM comunicado_tarefas ct JOIN agenda i ON i.id=ct.agenda JOIN matriculas m ON m.id=i.matricula JOIN vinculos v ON v.id=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE ct.comunicado=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável'`, id, u.ID, u.Version)
	}
	if err != nil {
		return v, err
	}
	if err = tx.Commit(); err != nil {
		return noticeDetail{}, err
	}
	return v, nil
}
