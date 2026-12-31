package main

import (
	"database/sql"
	"errors"
	"net/url"
)

// saveAgenda é usado pela interface e pela aprovação das propostas da API.
func saveAgenda(db recordDB, definition section, v *recordCommand) (string, error) {
	if msg := validate(definition, v.Values); msg != "" {
		return msg, nil
	}
	var enrollment string
	if err := db.QueryRow("SELECT matricula FROM dias WHERE id=?", v.Values["dia_id"]).Scan(&enrollment); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "Escolha um dia escolar válido.", nil
		}
		return "", err
	}
	v.Values["matricula"] = enrollment
	keys := make([]string, 0, len(definition.Fields)+1)
	for _, f := range definition.Fields {
		keys = append(keys, f.Key)
	}
	keys = append(keys, "matricula")
	return "", saveRecord(db, definition, keys, v)
}

// A chave composta impede vincular o item a uma disciplina de outra matrícula.
const agendaSchema = `
CREATE UNIQUE INDEX IF NOT EXISTS materia_vinculo ON materias(id,matricula);
CREATE TABLE IF NOT EXISTS agenda(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 matricula INTEGER NOT NULL REFERENCES matriculas(id),
 dia_id INTEGER NOT NULL,
 foto BLOB, mime TEXT,
 materia INTEGER,
 tipo TEXT NOT NULL, titulo TEXT NOT NULL, detalhes TEXT NOT NULL,
 data TEXT NOT NULL, hora TEXT NOT NULL, estado TEXT NOT NULL,
 CHECK((tipo='Foto da agenda') = (foto IS NOT NULL)),
 FOREIGN KEY(dia_id,matricula) REFERENCES dias(id,matricula),
 FOREIGN KEY(materia,matricula) REFERENCES materias(id,matricula));
CREATE INDEX IF NOT EXISTS agenda_dia ON agenda(dia_id);
CREATE INDEX IF NOT EXISTS agenda_data ON agenda(data,hora);
`

var itemTypes = []string{
	"Estudo ou revisão", "Lição de casa", "Entrega de trabalho", "Prova ou avaliação",
	"Apresentação", "Lembrete escolar", "Evento ou passeio", "Reunião",
	"Material a levar", "Autorização ou documento", "Advertência", "Recado", "Outro",
}
var itemStates = []string{"Pendente", "Em andamento", "Concluído", "Ciente", "Cancelado"}

var agenda = section{
	Key: "agenda", Title: "Agenda", New: "Adicionar item", Edit: "Editar item",
	Description: "Organize estudos, entregas e recados por data e matrícula.",
	Fields: []field{
		f("dia_id", "Dia escolar", "ref*"), f("materia", "Disciplina (opcional)", "ref"),
		choice("tipo", "Tipo", itemTypes...), f("titulo", "Título", "text*"),
		f("data", "Prazo ou data do compromisso (opcional)", "date"), f("hora", "Horário", "time"),
		choice("estado", "Situação", itemStates...), f("detalhes", "Conteúdo, páginas ou instruções", "textarea"),
	},
	Query: `SELECT i.id,i.titulo,i.tipo,i.estado,coalesce(strftime('%d/%m/%Y',i.data),''),i.hora,
 v.descricao,coalesce(t.nome,''),i.detalhes,d.id,strftime('%d/%m/%Y',d.data),coalesce((SELECT CAST(ct.comunicado AS TEXT) FROM comunicado_tarefas ct WHERE ct.agenda=i.id LIMIT 1),'')
 FROM agenda i JOIN dias d ON d.id=i.dia_id JOIN vinculos v ON v.id=i.matricula LEFT JOIN materias t ON t.id=i.materia
 WHERE (?='' OR i.dia_id=?) AND (?='' OR i.matricula=?) AND (?='' OR i.tipo=?) AND (?='' OR i.estado=?)
 ORDER BY i.estado IN ('Concluído','Ciente','Cancelado'),coalesce(nullif(i.data,''),d.data),i.hora='',i.hora,i.id`,
}

type agendaItem struct {
	ID, Title, Kind, State, Date, Time, Enrollment, Subject, Details, DayID, DayDate, NoticeID string
}
type agendaList struct {
	Items         []agendaItem
	Types, States []string
	Kind, State   string
}

func (a *app) loadAgenda(u identity, v *view, q url.Values) error {
	f := agendaFilter{Day: q.Get("dia"), Enrollment: q.Get("matricula"), Kind: q.Get("tipo"), State: q.Get("estado")}
	list, options, err := a.listAdminAgenda(u, f)
	if err != nil {
		return err
	}
	v.Options["matricula"] = options
	v.Filter = f.Enrollment
	v.Agenda = list
	return nil
}
