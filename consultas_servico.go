package main

import "database/sql"

func (a *app) listAccessibleChildren(u identity) ([]row, error) {
	if u.ID == 0 {
		if u.Role != "Administrador" {
			return nil, missingService()
		}
		return a.list(`SELECT id,nome FROM filhos ORDER BY nome`)
	}
	if u.Role != "Responsável" && u.Role != "Professor particular" {
		return nil, missingService()
	}
	return a.list(`SELECT f.id,f.nome FROM filhos f JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil=? ORDER BY f.nome`, u.ID, u.Version, u.Role)
}

func (a *app) queryReaderPanel(u identity, child, key string) (panel, error) {
	if u.ID == 0 || (u.Role != "Responsável" && u.Role != "Professor particular") {
		return panel{}, missingService()
	}
	children, err := a.listAccessibleChildren(u)
	if err != nil {
		return panel{}, err
	}
	allowed := false
	for _, c := range children {
		if c.ID == child {
			allowed = true
			break
		}
	}
	if !allowed {
		return panel{}, missingService()
	}
	for _, p := range readerPanels(u.Role == "Responsável") {
		if p.Key == key {
			p.Rows, err = a.list(readerScope+p.SQL, u.ID, u.Version, child)
			return p, err
		}
	}
	return panel{}, missingService()
}

func (a *app) getAgendaPhoto(u identity, id string) (photo, error) {
	var p photo
	var err error
	if u.ID == 0 && u.Role == "Administrador" {
		err = a.db.QueryRow(`SELECT foto,mime FROM agenda WHERE id=? AND foto IS NOT NULL`, id).Scan(&p.data, &p.mime)
	} else if u.ID != 0 && u.Role == "Responsável" {
		err = a.db.QueryRow(`SELECT i.foto,i.mime FROM agenda i JOIN matriculas m ON i.matricula=m.id JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND i.id=? AND i.foto IS NOT NULL`, u.ID, u.Version, id).Scan(&p.data, &p.mime)
	} else {
		return photo{}, missingService()
	}
	if err == sql.ErrNoRows {
		return photo{}, missingService()
	}
	return p, err
}

// Cada consulta parte das matrículas autorizadas. As rotas de escrita e de
// administração não fazem parte do painel de consulta.
const readerScope = `WITH permitidos AS (
 SELECT f.* FROM filhos f JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario
 WHERE u.id=? AND u.versao=? AND u.ativo=1 AND f.id=?
), vinc AS (SELECT m.* FROM matriculas m JOIN permitidos f ON f.id=m.filho) `

type panel struct {
	Key, Title, SQL string
	Labels          []string
	Rows            []row
}

func readerPanels(parent bool) []panel {
	agendaSQL := `SELECT i.id,i.titulo,i.tipo,i.estado,v.descricao,coalesce(t.nome,''),
 strftime('%d/%m/%Y',d.data),coalesce(strftime('%d/%m/%Y',i.data),''),i.hora,i.detalhes,coalesce((SELECT CAST(ct.comunicado AS TEXT) FROM comunicado_tarefas ct WHERE ct.agenda=i.id LIMIT 1),'')
 FROM vinc m JOIN agenda i ON i.matricula=m.id JOIN dias d ON d.id=i.dia_id
 JOIN vinculos v ON v.id=m.id LEFT JOIN materias t ON t.id=i.materia`
	if !parent {
		agendaSQL += ` WHERE i.tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação','Material a levar')`
	}
	panels := []panel{
		{Key: "agenda", Title: "Agenda", Labels: []string{"Título", "Tipo", "Situação", "Matrícula", "Disciplina", "Dia escolar", "Prazo ou compromisso", "Horário", "Detalhes", "Comunicado"}, SQL: agendaSQL + ` ORDER BY i.estado IN ('Concluído','Cancelado','Ciente'),coalesce(nullif(i.data,''),d.data),i.hora`},
		{Key: "aulas", Title: "Grade semanal", Labels: []string{"Dia", "Disciplina", "Início", "Fim", "Matrícula"}, SQL: `SELECT a.id,a.dia,t.nome,a.inicio,a.fim,v.descricao FROM vinc m JOIN materias t ON t.matricula=m.id JOIN aulas a ON a.materia=t.id JOIN vinculos v ON v.id=m.id ORDER BY CASE a.dia WHEN 'Segunda-feira' THEN 1 WHEN 'Terça-feira' THEN 2 WHEN 'Quarta-feira' THEN 3 WHEN 'Quinta-feira' THEN 4 WHEN 'Sexta-feira' THEN 5 WHEN 'Sábado' THEN 6 ELSE 7 END,a.inicio`},
		{Key: "materias", Title: "Disciplinas", Labels: []string{"Disciplina", "Matrícula", "Professor(a)"}, SQL: `SELECT t.id,t.nome,v.descricao,coalesce(p.nome,'') FROM vinc m JOIN materias t ON t.matricula=m.id JOIN vinculos v ON v.id=m.id LEFT JOIN professores p ON p.id=t.professor ORDER BY t.nome`},
	}
	if parent {
		panels = append(panels,
			panel{Key: "dias", Title: "Dias escolares", Labels: []string{"Data", "Matrícula", "Frequência", "Motivo", "Histórico"}, SQL: `SELECT d.id,strftime('%d/%m/%Y',d.data),v.descricao,d.frequencia,d.motivo,d.historico FROM vinc m JOIN dias d ON d.matricula=m.id JOIN vinculos v ON v.id=m.id ORDER BY d.data DESC`},
			panel{Key: "filhos", Title: "Dados do filho", Labels: []string{"Nome", "Nascimento", "Observações"}, SQL: "SELECT id,nome,coalesce(strftime('%d/%m/%Y',nascimento),''),notas FROM permitidos"},
			panel{Key: "matriculas", Title: "Matrículas", Labels: []string{"Matrícula", "Turno", "Número", "Início", "Fim", "Situação", "Ano letivo", "Início do ano", "Fim do ano", "Situação do ano", "Curso"}, SQL: `SELECT m.id,v.descricao,m.turno,m.numero,m.inicio,m.fim,m.estado,a.ano,a.inicio,a.fim,a.estado,coalesce(c.nome,'Não vinculado') FROM vinc m JOIN vinculos v ON v.id=m.id JOIN anos a ON a.id=m.letivo LEFT JOIN cursos c ON c.id=m.curso ORDER BY a.ano DESC`},
			panel{Key: "escolas", Title: "Escolas", Labels: []string{"Escola", "Tipo", "Telefone", "E-mail", "Endereço", "Site", "Coordenação", "Situação", "Observações"}, SQL: `SELECT DISTINCT e.id,e.nome,e.tipo,e.telefone,e.email,e.endereco,e.site,e.coordenacao,e.estado,e.notas FROM vinc m JOIN escolas e ON e.id=m.escola`},
			panel{Key: "professores", Title: "Professores", Labels: []string{"Professor(a)", "Telefone", "E-mail"}, SQL: `SELECT DISTINCT p.id,p.nome,p.telefone,p.email FROM vinc m JOIN materias t ON t.matricula=m.id JOIN professores p ON p.id=t.professor`})
	}
	return panels
}
