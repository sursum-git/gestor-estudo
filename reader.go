package main

import (
	"database/sql"
	"net/http"
	"strings"
)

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
type readerView struct {
	User     identity
	Children []row
	Child    string
	Panels   []panel
	Current  panel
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
		{Key: "agenda", Title: "Agenda", Labels: []string{"Título", "Tipo", "Situação", "Matrícula", "Matéria", "Dia escolar", "Prazo ou compromisso", "Horário", "Detalhes", "Comunicado"}, SQL: agendaSQL + ` ORDER BY i.estado IN ('Concluído','Cancelado','Ciente'),coalesce(nullif(i.data,''),d.data),i.hora`},
		{Key: "aulas", Title: "Grade semanal", Labels: []string{"Dia", "Matéria", "Início", "Fim", "Matrícula"}, SQL: `SELECT a.id,a.dia,t.nome,a.inicio,a.fim,v.descricao FROM vinc m JOIN materias t ON t.matricula=m.id JOIN aulas a ON a.materia=t.id JOIN vinculos v ON v.id=m.id ORDER BY CASE a.dia WHEN 'Segunda-feira' THEN 1 WHEN 'Terça-feira' THEN 2 WHEN 'Quarta-feira' THEN 3 WHEN 'Quinta-feira' THEN 4 WHEN 'Sexta-feira' THEN 5 WHEN 'Sábado' THEN 6 ELSE 7 END,a.inicio`},
		{Key: "materias", Title: "Matérias", Labels: []string{"Matéria", "Matrícula", "Professor(a)"}, SQL: `SELECT t.id,t.nome,v.descricao,coalesce(p.nome,'') FROM vinc m JOIN materias t ON t.matricula=m.id JOIN vinculos v ON v.id=m.id LEFT JOIN professores p ON p.id=t.professor ORDER BY t.nome`},
	}
	if parent {
		panels = append(panels,
			panel{Key: "dias", Title: "Dias escolares", Labels: []string{"Data", "Matrícula", "Frequência", "Motivo", "Histórico"}, SQL: `SELECT d.id,strftime('%d/%m/%Y',d.data),v.descricao,d.frequencia,d.motivo,d.historico FROM vinc m JOIN dias d ON d.matricula=m.id JOIN vinculos v ON v.id=m.id ORDER BY d.data DESC`},
			panel{Key: "filhos", Title: "Dados do filho", Labels: []string{"Nome", "Nascimento", "Observações"}, SQL: "SELECT id,nome,coalesce(strftime('%d/%m/%Y',nascimento),''),notas FROM permitidos"},
			panel{Key: "matriculas", Title: "Matrículas", Labels: []string{"Matrícula", "Turno", "Número", "Início", "Fim", "Situação", "Ano letivo", "Início do ano", "Fim do ano", "Situação do ano"}, SQL: `SELECT m.id,v.descricao,m.turno,m.numero,m.inicio,m.fim,m.estado,a.ano,a.inicio,a.fim,a.estado FROM vinc m JOIN vinculos v ON v.id=m.id JOIN anos a ON a.id=m.letivo ORDER BY a.ano DESC`},
			panel{Key: "escolas", Title: "Escolas", Labels: []string{"Escola", "Tipo", "Telefone", "E-mail", "Endereço", "Site", "Coordenação", "Situação", "Observações"}, SQL: `SELECT DISTINCT e.id,e.nome,e.tipo,e.telefone,e.email,e.endereco,e.site,e.coordenacao,e.estado,e.notas FROM vinc m JOIN escolas e ON e.id=m.escola`},
			panel{Key: "professores", Title: "Professores", Labels: []string{"Professor(a)", "Telefone", "E-mail"}, SQL: `SELECT DISTINCT p.id,p.nome,p.telefone,p.email FROM vinc m JOIN materias t ON t.matricula=m.id JOIN professores p ON p.id=t.professor`})
	}
	return panels
}

func (a *app) reader(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != "GET" {
		http.Error(w, "Acesso somente para consulta.", 403)
		return
	}
	parent := u.Role == "Responsável"
	if r.URL.Path == "/foto" && parent {
		var p photo
		err := a.db.QueryRow(`SELECT i.foto,i.mime FROM agenda i JOIN matriculas m ON i.matricula=m.id
 JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario
 WHERE u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável' AND i.id=? AND i.foto IS NOT NULL`, u.ID, u.Version, r.URL.Query().Get("id")).Scan(&p.data, &p.mime)
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", p.mime)
		w.Write(p.data)
		return
	}
	v := readerView{User: u, Panels: readerPanels(parent)}
	key := strings.TrimPrefix(r.URL.Path, "/")
	if key == "" {
		key = "agenda"
	}
	for _, p := range v.Panels {
		if p.Key == key {
			v.Current = p
		}
	}
	if v.Current.Key == "" || r.URL.Query().Has("novo") || r.URL.Query().Has("id") || r.URL.Query().Has("abrir") {
		http.NotFound(w, r)
		return
	}
	var err error
	v.Children, err = a.list(`SELECT f.id,f.nome FROM filhos f JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario WHERE u.id=? AND u.versao=? AND u.ativo=1 ORDER BY f.nome`, u.ID, u.Version)
	if err != nil {
		fail(w, err)
		return
	}
	v.Child = r.URL.Query().Get("filho")
	if v.Child == "" && len(v.Children) > 0 {
		v.Child = v.Children[0].ID
	}
	if v.Child != "" {
		allowed := false
		for _, child := range v.Children {
			if child.ID == v.Child {
				allowed = true
			}
		}
		if !allowed {
			http.NotFound(w, r)
			return
		}
		v.Current.Rows, err = a.list(readerScope+v.Current.SQL, u.ID, u.Version, v.Child)
		if err != nil {
			fail(w, err)
			return
		}
	}
	render(w, map[string]any{"Title": v.Current.Title, "Reader": v})
}
