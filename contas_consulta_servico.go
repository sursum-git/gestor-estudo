package main

import "database/sql"

func (a *app) adminOnly(u identity) error {
	if u.ID != 0 || u.Role != "Administrador" {
		return &serviceError{403, "Sem permissão"}
	}
	return nil
}

func (a *app) countPendingRegistrations(u identity) (int, error) {
	if err := a.adminOnly(u); err != nil {
		return 0, err
	}
	var count int
	err := a.db.QueryRow(`SELECT count(*) FROM cadastro_solicitacoes WHERE status='Pendente'`).Scan(&count)
	return count, err
}

type accountDetails struct {
	ID, Name, Role    string
	Active            bool
	Children, Classes map[string]bool
}

func (a *app) getAccount(u identity, id string) (accountDetails, error) {
	v := accountDetails{ID: id, Children: map[string]bool{}, Classes: map[string]bool{}}
	if err := a.adminOnly(u); err != nil {
		return v, err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	err = tx.QueryRow(`SELECT login,perfil,ativo FROM usuarios WHERE id=?`, id).Scan(&v.Name, &v.Role, &v.Active)
	if err == sql.ErrNoRows {
		return v, missingService()
	}
	if err != nil {
		return v, err
	}
	links, err := listFrom(tx, `SELECT filho FROM acessos WHERE usuario=?`, id)
	if err != nil {
		return v, err
	}
	for _, l := range links {
		v.Children[l.ID] = true
	}
	links, err = listFrom(tx, `SELECT turma FROM turma_professor WHERE usuario=?`, id)
	if err != nil {
		return v, err
	}
	for _, l := range links {
		v.Classes[l.ID] = true
	}
	if err = tx.Commit(); err != nil {
		return accountDetails{}, err
	}
	return v, nil
}

func (a *app) listAccountOptions(u identity) (children, classes, users []row, err error) {
	if err = a.adminOnly(u); err != nil {
		return
	}
	children, err = a.list(refs["filho"])
	if err != nil {
		return
	}
	classes, err = a.list(`SELECT t.id,e.nome || ' · ' || y.ano || ' · ' || t.nivel || ' · Turma ' || t.nome FROM turmas t JOIN escolas e ON e.id=t.escola JOIN anos y ON y.id=t.letivo ORDER BY e.nome,y.ano DESC,t.nivel,t.nome`)
	if err != nil {
		return
	}
	users, err = a.list(`SELECT u.id,u.login,u.perfil,CASE u.ativo WHEN 1 THEN 'Ativo' ELSE 'Inativo' END,coalesce(group_concat(f.nome,', '),'Sem vínculos') FROM usuarios u LEFT JOIN acessos x ON x.usuario=u.id LEFT JOIN filhos f ON f.id=x.filho GROUP BY u.id ORDER BY u.login`)
	return
}
