package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type integrationToken struct{ ID, Name, Scope string }
type integrationProposal struct{ ID, Title, Kind, Child, Day, Subject, Deadline, Time, Details string }

type agendaAPIContext struct {
	DayID        int    `json:"dia_id"`
	Date         string `json:"data"`
	EnrollmentID int    `json:"matricula_id"`
	Child        string `json:"crianca"`
	SubjectID    int    `json:"disciplina_id"`
	Subject      string `json:"disciplina"`
}
type agendaAPIItem struct {
	ID        int    `json:"id"`
	DayID     int    `json:"dia_id"`
	SubjectID int    `json:"disciplina_id"`
	Kind      string `json:"tipo"`
	Title     string `json:"titulo"`
	Details   string `json:"detalhes"`
	Date      string `json:"data"`
	Time      string `json:"hora"`
	State     string `json:"estado"`
}

// A credencial, os vínculos e a operação são conferidos na mesma transação.
func integrationTransaction[T any](a *app, p *servicePrincipal, operation string, run func(recordDB, identity) (T, error)) (T, error) {
	var zero T
	tx, err := a.db.Begin()
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	u, err := p.resolveForDB(a, tx, operation)
	if err != nil {
		return zero, err
	}
	value, err := run(tx, u)
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	return value, nil
}

func (a *app) listAPIContext(u identity) ([]agendaAPIContext, error) {
	return listAPIContextDB(a.db, u)
}
func listAPIContextDB(db recordDB, u identity) ([]agendaAPIContext, error) {
	if err := authorizeIntegrationOwnerDB(db, u); err != nil {
		return nil, err
	}
	rs, err := db.Query(`SELECT coalesce(d.id,0),coalesce(d.data,''),m.id,f.nome,coalesce(t.id,0),coalesce(t.nome,'') FROM matriculas m JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' LEFT JOIN dias d ON d.matricula=m.id LEFT JOIN materias t ON t.matricula=m.id WHERE x.usuario=? ORDER BY d.data DESC,t.nome LIMIT 2000`, u.Version, u.ID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []agendaAPIContext{}
	for rs.Next() {
		var x agendaAPIContext
		if err = rs.Scan(&x.DayID, &x.Date, &x.EnrollmentID, &x.Child, &x.SubjectID, &x.Subject); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (a *app) listAPIAgenda(u identity) ([]agendaAPIItem, error) {
	return listAPIAgendaDB(a.db, u)
}
func listAPIAgendaDB(db recordDB, u identity) ([]agendaAPIItem, error) {
	if err := authorizeIntegrationOwnerDB(db, u); err != nil {
		return nil, err
	}
	rs, err := db.Query(`SELECT i.id,i.dia_id,coalesce(i.materia,0),i.tipo,i.titulo,i.detalhes,i.data,i.hora,i.estado FROM agenda i JOIN matriculas m ON m.id=i.matricula JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' WHERE x.usuario=? AND i.foto IS NULL ORDER BY i.id DESC LIMIT 500`, u.Version, u.ID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []agendaAPIItem{}
	for rs.Next() {
		var x agendaAPIItem
		if err = rs.Scan(&x.ID, &x.DayID, &x.SubjectID, &x.Kind, &x.Title, &x.Details, &x.Date, &x.Time, &x.State); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (a *app) submitAgendaProposal(u identity, p propostaAgenda) (int64, error) {
	return submitAgendaProposalDB(a.db, u, p)
}
func submitAgendaProposalDB(db recordDB, u identity, p propostaAgenda) (int64, error) {
	if err := authorizeIntegrationOwnerDB(db, u); err != nil {
		return 0, err
	}
	if p.Dia < 0 || p.Disciplina < 0 || (p.Dia > 0 && (p.Matricula != 0 || p.DataRegistro != "")) || (p.Dia == 0 && (p.Matricula <= 0 || p.DataRegistro == "")) {
		return 0, invalidService("Dia ou disciplina inválidos.")
	}
	if p.Dia <= 0 {
		if d, e := time.Parse(time.DateOnly, p.DataRegistro); e != nil || d.Format(time.DateOnly) != p.DataRegistro {
			return 0, invalidService("Data de registro inválida.")
		}
	}
	if msg := validate(agenda, p.values()); msg != "" {
		return 0, invalidService(msg)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return 0, invalidService("Dados inválidos.")
	}
	var res sql.Result
	if p.Dia > 0 {
		res, err = db.Exec(`INSERT INTO integracao_propostas(usuario,dia,matricula,data_registro,dados) SELECT u.id,d.id,m.id,d.data,? FROM dias d JOIN matriculas m ON m.id=d.matricula JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE d.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND (?=0 OR EXISTS(SELECT 1 FROM materias s WHERE s.id=? AND s.matricula=m.id))`, string(data), p.Dia, u.ID, u.Version, p.Disciplina, p.Disciplina)
	} else {
		res, err = db.Exec(`INSERT INTO integracao_propostas(usuario,matricula,data_registro,dados) SELECT u.id,m.id,?,? FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND (?=0 OR EXISTS(SELECT 1 FROM materias s WHERE s.id=? AND s.matricula=m.id))`, p.DataRegistro, string(data), p.Matricula, u.ID, u.Version, p.Disciplina, p.Disciplina)
	}
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, &serviceError{404, "Dia ou disciplina não encontrados."}
	}
	return res.LastInsertId()
}

func (a *app) authorizeIntegrationOwner(u identity) error {
	return authorizeIntegrationOwnerDB(a.db, u)
}
func authorizeIntegrationOwnerDB(db recordDB, u identity) error {
	if u.ID == 0 || u.Role != "Responsável" {
		return &serviceError{403, "Disponível para responsáveis."}
	}
	return authorizeResponsibleDB(db, u)
}

func (a *app) createIntegrationToken(u identity, name string) (string, error) {
	return a.createScopedIntegrationToken(u, name, "agenda")
}

func (a *app) createScopedIntegrationToken(u identity, name, scope string) (string, error) {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if scope == "" {
		scope = "agenda"
	}
	if scope != "agenda" && scope != "periodos" {
		return "", invalidService("Escolha uma finalidade válida para a chave.")
	}
	if name == "" || len(name) > 80 {
		return "", invalidService("Informe um nome válido.")
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(token))
	res, err := a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash,escopo) SELECT id,versao,?,?,? FROM usuarios WHERE id=? AND versao=? AND ativo=1 AND perfil='Responsável'`, name, h[:], scope, u.ID, u.Version)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", missingService()
	}
	return token, nil
}

func (a *app) revokeIntegrationToken(u identity, id string) error {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return err
	}
	_, err := a.db.Exec(`DELETE FROM integracao_tokens WHERE id=? AND usuario=? AND EXISTS(SELECT 1 FROM usuarios WHERE id=? AND versao=? AND ativo=1 AND perfil='Responsável')`, id, u.ID, u.ID, u.Version)
	return err
}

func (a *app) listIntegrationTokens(u identity) ([]integrationToken, error) {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return nil, err
	}
	rs, err := a.db.Query(`SELECT t.id,t.nome,t.escopo FROM integracao_tokens t JOIN usuarios u ON u.id=t.usuario WHERE t.usuario=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' ORDER BY t.id`, u.ID, u.Version)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var result []integrationToken
	for rs.Next() {
		var item integrationToken
		if err = rs.Scan(&item.ID, &item.Name, &item.Scope); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rs.Err()
}

func (a *app) listIntegrationProposals(u identity) ([]integrationProposal, error) {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return nil, err
	}
	rs, err := a.db.Query(`SELECT p.id,json_extract(p.dados,'$.titulo'),json_extract(p.dados,'$.tipo'),f.nome,coalesce(p.data_registro,d.data),coalesce(s.nome,''),json_extract(p.dados,'$.data'),json_extract(p.dados,'$.hora'),json_extract(p.dados,'$.detalhes') FROM integracao_propostas p LEFT JOIN dias d ON d.id=p.dia JOIN matriculas m ON m.id=coalesce(p.matricula,d.matricula) JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id AND x.usuario=p.usuario JOIN usuarios u ON u.id=x.usuario AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' LEFT JOIN materias s ON s.id=json_extract(p.dados,'$.disciplina_id') AND s.matricula=m.id WHERE p.usuario=? AND p.situacao='Pendente' ORDER BY p.id`, u.Version, u.ID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var result []integrationProposal
	for rs.Next() {
		var p integrationProposal
		if err = rs.Scan(&p.ID, &p.Title, &p.Kind, &p.Child, &p.Day, &p.Subject, &p.Deadline, &p.Time, &p.Details); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rs.Err()
}

func (a *app) rejectIntegrationProposal(u identity, id string) error {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return err
	}
	_, err := a.db.Exec(`UPDATE integracao_propostas SET situacao='Descartada' WHERE id=? AND usuario=? AND situacao='Pendente' AND EXISTS(SELECT 1 FROM usuarios WHERE id=? AND versao=? AND ativo=1 AND perfil='Responsável')`, id, u.ID, u.ID, u.Version)
	return err
}

func (a *app) authenticateIntegrationToken(token string) (identity, bool) {
	if len(token) == 0 || len(token) > 128 {
		return identity{}, false
	}
	h := sha256.Sum256([]byte(token))
	var u identity
	err := a.db.QueryRow(`SELECT u.id,u.versao,u.login,u.perfil FROM integracao_tokens t JOIN usuarios u ON u.id=t.usuario WHERE t.hash=? AND u.ativo=1 AND u.versao=t.versao AND u.perfil='Responsável'`, h[:]).Scan(&u.ID, &u.Version, &u.Name, &u.Role)
	return u, err == nil
}

func (a *app) approveProposal(u identity, id string) (string, error) {
	if err := a.authorizeIntegrationOwner(u); err != nil {
		return "", err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var data, registrationDate string
	var enrollment int
	err = tx.QueryRow(`SELECT p.dados,m.id,coalesce(p.data_registro,d.data) FROM integracao_propostas p LEFT JOIN dias d ON d.id=p.dia JOIN matriculas m ON m.id=coalesce(p.matricula,d.matricula) JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE p.id=? AND p.usuario=? AND x.usuario=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND p.situacao='Pendente'`, id, u.ID, u.ID, u.Version).Scan(&data, &enrollment, &registrationDate)
	if err == sql.ErrNoRows {
		return "Proposta não encontrada ou acesso encerrado.", nil
	}
	if err != nil {
		return "", err
	}
	var p propostaAgenda
	if err = json.Unmarshal([]byte(data), &p); err != nil {
		return "", err
	}
	var valid bool
	err = tx.QueryRow(`SELECT (?=0 OR EXISTS(SELECT 1 FROM materias s WHERE s.id=? AND s.matricula=?))`, p.Disciplina, p.Disciplina, enrollment).Scan(&valid)
	if err != nil {
		return "", err
	}
	if !valid {
		return "A disciplina não pertence mais à matrícula.", nil
	}
	if _, err = tx.Exec(`INSERT OR IGNORE INTO dias(matricula,data) VALUES(?,?)`, enrollment, registrationDate); err != nil {
		return "", err
	}
	if err = tx.QueryRow(`SELECT id FROM dias WHERE matricula=? AND data=?`, enrollment, registrationDate).Scan(&p.Dia); err != nil {
		return "", err
	}
	v := recordCommand{Values: p.values()}
	msg, err := saveAgenda(tx, agenda, &v)
	if err != nil {
		return "", err
	}
	if msg != "" {
		return msg, nil
	}
	res, err := tx.Exec(`UPDATE integracao_propostas SET situacao='Aprovada',agenda=? WHERE id=? AND usuario=? AND situacao='Pendente'`, v.ID, id, u.ID)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return "", fmt.Errorf("proposta já processada")
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return "Item confirmado na agenda.", nil
}
