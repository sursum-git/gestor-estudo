package main

import (
	"sort"
	"strconv"
)

type accountDetailsV1 struct {
	ID                 int64
	Name, Role         string
	Active             bool
	ChildIDs, ClassIDs []int64
}
type accountWriteV1 struct {
	ID                 int64
	Name, Role         string
	Active             bool
	ChildIDs, ClassIDs []int64
	Password           string
}
type integrationKeyV1 struct {
	ID   int64
	Name string
}
type proposalV1 struct {
	ID                                                           int64
	Title, Kind, Child, Day, Discipline, Deadline, Time, Details string
}
type agendaProposalV1 struct {
	DayID, DisciplineID                  int
	EnrollmentID                         int
	RegistrationDate                     string
	Kind, Title, Details, Deadline, Time string
}
type pushConfigV1 struct {
	Available bool
	PublicKey string
}
type pushSubscriptionV1 struct{ Action, Endpoint, Key, Auth string }

// Operações sensíveis exigem sessão. Um token de integração não pode gerenciar
// contas, criar outras chaves, nem aprovar propostas que ele mesmo enviou.
func (s serviceV1) interactive(p *servicePrincipal, operation string) (identity, error) {
	if p == nil || p.byToken {
		return identity{}, &serviceError{403, "Operação disponível somente em sessão"}
	}
	return p.resolveFor(s.app, operation)
}

// A proposta fica pendente; a confirmação continua sendo feita pelo responsável.
func (s serviceV1) proposeAgenda(p *servicePrincipal, c agendaProposalV1) (int64, error) {
	return integrationTransaction(s.app, p, "agenda.propor", func(db recordDB, u identity) (int64, error) {
		return submitAgendaProposalDB(db, u, propostaAgenda{Dia: c.DayID, Matricula: c.EnrollmentID, DataRegistro: c.RegistrationDate, Disciplina: c.DisciplineID, Tipo: c.Kind, Titulo: c.Title, Detalhes: c.Details, Data: c.Deadline, Hora: c.Time})
	})
}
func (s serviceV1) account(p *servicePrincipal, id int64) (accountDetailsV1, error) {
	var out accountDetailsV1
	u, err := s.interactive(p, "contas.consultar")
	if err != nil {
		return out, err
	}
	if id < 1 {
		return out, invalidService("Conta inválida")
	}
	a, err := s.app.getAccount(u, formatID(id))
	if err != nil {
		return out, err
	}
	out = accountDetailsV1{ID: id, Name: a.Name, Role: a.Role, Active: a.Active, ChildIDs: []int64{}, ClassIDs: []int64{}}
	for key := range a.Children {
		n, e := strconv.ParseInt(key, 10, 64)
		if e != nil {
			return accountDetailsV1{}, e
		}
		out.ChildIDs = append(out.ChildIDs, n)
	}
	for key := range a.Classes {
		n, e := strconv.ParseInt(key, 10, 64)
		if e != nil {
			return accountDetailsV1{}, e
		}
		out.ClassIDs = append(out.ClassIDs, n)
	}
	sort.Slice(out.ChildIDs, func(i, j int) bool { return out.ChildIDs[i] < out.ChildIDs[j] })
	sort.Slice(out.ClassIDs, func(i, j int) bool { return out.ClassIDs[i] < out.ClassIDs[j] })
	return out, nil
}
func (s serviceV1) saveAccount(p *servicePrincipal, c accountWriteV1, confirmed bool) error {
	u, err := s.interactive(p, "contas.gravar")
	if err != nil {
		return err
	}
	if !confirmed {
		return invalidService("Confirme a alteração da conta")
	}
	if c.ID < 0 {
		return invalidService("Conta inválida")
	}
	cmd := accountCommand{Name: c.Name, Role: c.Role, Active: c.Active, Selected: map[string]bool{}, SelectedClasses: map[string]bool{}}
	if c.ID > 0 {
		cmd.ID = formatID(c.ID)
	}
	for _, id := range c.ChildIDs {
		if id < 1 {
			return invalidService("Criança inválida")
		}
		cmd.Selected[formatID(id)] = true
	}
	for _, id := range c.ClassIDs {
		if id < 1 {
			return invalidService("Turma inválida")
		}
		cmd.SelectedClasses[formatID(id)] = true
	}
	return s.app.saveAccount(u, cmd, c.Password)
}
func (s serviceV1) integrationKeys(p *servicePrincipal, page pageV1) ([]integrationKeyV1, error) {
	u, err := s.interactive(p, "integracoes.chaves")
	if err != nil {
		return nil, err
	}
	if err = s.app.authorizeIntegrationOwner(u); err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rows, err := s.app.db.Query(`SELECT t.id,t.nome FROM integracao_tokens t JOIN usuarios u ON u.id=t.usuario WHERE t.usuario=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND t.id>? ORDER BY t.id LIMIT ?`, u.ID, u.Version, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []integrationKeyV1{}
	for rows.Next() {
		var x integrationKeyV1
		if err = rows.Scan(&x.ID, &x.Name); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// A chave é devolvida uma única vez para a interface interativa e nunca é logada.
func (s serviceV1) createIntegrationKey(p *servicePrincipal, name string, confirmed bool) (string, error) {
	u, err := s.interactive(p, "integracoes.criar_chave")
	if err != nil {
		return "", err
	}
	if !confirmed {
		return "", invalidService("Confirme a criação da chave")
	}
	return s.app.createIntegrationToken(u, name)
}
func (s serviceV1) revokeIntegrationKey(p *servicePrincipal, id int64, confirmed bool) error {
	u, err := s.interactive(p, "integracoes.revogar_chave")
	if err != nil {
		return err
	}
	if id < 1 || !confirmed {
		return invalidService("Confirme a revogação da chave")
	}
	return s.app.revokeIntegrationToken(u, formatID(id))
}
func (s serviceV1) integrationProposals(p *servicePrincipal, page pageV1) ([]proposalV1, error) {
	u, err := s.interactive(p, "integracoes.propostas")
	if err != nil {
		return nil, err
	}
	if err = s.app.authorizeIntegrationOwner(u); err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rows, err := s.app.db.Query(`SELECT p.id,json_extract(p.dados,'$.titulo'),json_extract(p.dados,'$.tipo'),f.nome,coalesce(p.data_registro,d.data),coalesce(s.nome,''),json_extract(p.dados,'$.data'),json_extract(p.dados,'$.hora'),json_extract(p.dados,'$.detalhes') FROM integracao_propostas p LEFT JOIN dias d ON d.id=p.dia JOIN matriculas m ON m.id=coalesce(p.matricula,d.matricula) JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id AND x.usuario=p.usuario JOIN usuarios u ON u.id=x.usuario AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' LEFT JOIN materias s ON s.id=json_extract(p.dados,'$.disciplina_id') AND s.matricula=m.id WHERE p.usuario=? AND p.situacao='Pendente' AND p.id>? ORDER BY p.id LIMIT ?`, u.Version, u.ID, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []proposalV1{}
	for rows.Next() {
		var x proposalV1
		if err = rows.Scan(&x.ID, &x.Title, &x.Kind, &x.Child, &x.Day, &x.Discipline, &x.Deadline, &x.Time, &x.Details); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s serviceV1) decideProposal(p *servicePrincipal, id int64, approve, confirmed bool) (string, error) {
	u, err := s.interactive(p, "integracoes.decidir_proposta")
	if err != nil {
		return "", err
	}
	if id < 1 || !confirmed {
		return "", invalidService("Confirme a decisão")
	}
	if approve {
		return s.app.approveProposal(u, formatID(id))
	}
	return "", s.app.rejectIntegrationProposal(u, formatID(id))
}
func (s serviceV1) pushConfig(p *servicePrincipal) (pushConfigV1, error) {
	u, err := s.interactive(p, "push.configuracao")
	if err != nil {
		return pushConfigV1{}, err
	}
	if err = s.app.authorizeResponsible(u); err != nil {
		return pushConfigV1{}, err
	}
	c := readPushConfig()
	return pushConfigV1{Available: c.configured(), PublicKey: c.Public}, nil
}
func (s serviceV1) changePush(p *servicePrincipal, c pushSubscriptionV1) error {
	u, err := s.interactive(p, "push.inscricao")
	if err != nil {
		return err
	}
	return s.app.changePushSubscription(u, pushSubscriptionCommand{Action: c.Action, Endpoint: c.Endpoint, Key: c.Key, Auth: c.Auth}, readPushConfig())
}
