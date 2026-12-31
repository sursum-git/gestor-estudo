package main

func (a *app) listSharedNotifications(u identity, class string) ([]row, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := authorizeSharedClassDB(tx, u, class); err != nil {
		return nil, err
	}
	if u.ID == 0 {
		return nil, nil
	}
	rows, err := listFrom(tx, `SELECT id,mensagem FROM notificacoes WHERE usuario=? AND turma=? AND lida=0 ORDER BY id DESC`, u.ID, class)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return rows, nil
}

func (a *app) listSharedItems(u identity, class string) ([]sharedItem, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := authorizeSharedClassDB(tx, u, class); err != nil {
		return nil, err
	}
	rs, err := tx.Query(`SELECT i.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome,
 CASE WHEN i.autor=0 THEN 'Administração' WHEN u.perfil='Professor particular' THEN 'Professora: ' || u.login ELSE 'Responsável: ' || u.login END,i.tipo,i.titulo,i.disciplina,i.detalhes,
 strftime('%d/%m/%Y',i.data),i.hora,CAST((SELECT count(*) FROM agenda_turma_confirmacoes c WHERE c.item=i.id) AS TEXT),
 EXISTS(SELECT 1 FROM agenda_turma_confirmacoes c WHERE c.item=i.id AND c.usuario=?),i.autor,i.data,
 coalesce((SELECT group_concat(motivo, ' · ') FROM agenda_turma_sinalizacoes s WHERE s.item=i.id AND s.estado='Aberta'),'')
 FROM agenda_turma i JOIN turmas t ON t.id=i.turma JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo LEFT JOIN usuarios u ON u.id=i.autor WHERE i.turma=? ORDER BY i.data DESC,i.hora DESC,i.id DESC`, u.ID, class)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var result []sharedItem
	for rs.Next() {
		var i sharedItem
		var author int
		if err = rs.Scan(&i.ID, &i.Class, &i.Author, &i.Type, &i.Title, &i.Subject, &i.Details, &i.Date, &i.Time, &i.Confirmations, &i.Confirmed, &author, &i.RawDate, &i.Reports); err != nil {
			return nil, err
		}
		i.CanEdit = u.ID == 0 || u.ID == author
		result = append(result, i)
	}
	if err = rs.Err(); err != nil {
		return nil, err
	}
	if err = rs.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (a *app) sharedClasses(u identity) ([]row, error) {
	return sharedClassesDB(a.db, u)
}
func sharedClassesDB(db recordDB, u identity) ([]row, error) {
	if err := authorizeKnownUserDB(db, u); err != nil {
		return nil, err
	}
	if u.ID == 0 {
		return listFrom(db, `SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turmas t JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`)
	}
	if u.Role == "Professor particular" {
		return listFrom(db, `SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turma_professor x JOIN turmas t ON t.id=x.turma JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo
 JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`, u.ID, u.Version)
	}
	if u.Role != "Responsável" {
		return nil, nil
	}
	return listFrom(db, `SELECT DISTINCT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome
 FROM turmas t JOIN matriculas m ON m.turma_id=t.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo
 WHERE u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`, u.ID, u.Version)
}

func (a *app) sharedEnrollments(u identity, class string) ([]row, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := authorizeSharedClassDB(tx, u, class); err != nil {
		return nil, err
	}
	if u.ID == 0 {
		rows, err := listFrom(tx, `SELECT m.id,f.nome || ' · ' || m.nivel || CASE WHEN m.turma<>'' THEN ' · Turma ' || m.turma ELSE '' END
 FROM matriculas m JOIN filhos f ON f.id=m.filho WHERE m.turma_id=? ORDER BY f.nome`, class)
		if err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		return rows, nil
	}
	rows, err := listFrom(tx, `SELECT DISTINCT m.id,f.nome || ' · ' || m.nivel || CASE WHEN m.turma<>'' THEN ' · Turma ' || m.turma ELSE '' END
 FROM matriculas m JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario
 WHERE m.turma_id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND m.estado='Ativa' ORDER BY f.nome`, class, u.ID, u.Version)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return rows, nil
}
