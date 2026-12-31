package main

import (
	"database/sql"
	"strconv"
	"time"
)

// Estes contratos são internos. A existência deles não publica endpoints nem MCP.
type serviceV1 struct{ app *app }
type pageV1 struct {
	AfterID int64
	Limit   int
}
type childV1 struct {
	ID   int64
	Name string
}
type disciplineV1 struct {
	ID, ChildID, EnrollmentID int64
	Name                      string
	TeacherID                 *int64
}
type agendaEntryV1 struct {
	ID, ChildID, EnrollmentID, DayID                        int64
	DisciplineID                                            *int64
	Kind, Title, Details, SchoolDate, Deadline, Time, State string
}
type noticeV1 struct {
	ID, SchoolID, AuthorID int64
	ClassID                *int64
	Received, Title, Text  string
}
type subjectV1 struct {
	ID, DisciplineID, ChildID                int64
	Name, State, Notes, StudiedAt, LearnedAt string
}
type studyTaskV1 struct {
	ID                                                                   int64
	Title, Kind, Discipline, SchoolDate, Deadline, DeadlineTime, Warning string
	EstimatedMinutes, AdvanceDays, CompletedMinutes, RemainingMinutes    int
	Scheduled, Overdue                                                   bool
}
type studySlotEntryV1 struct {
	TaskID          int64
	Title, Deadline string
	Minutes         int
}
type studySlotV1 struct {
	Date                                                         string
	CapacityMinutes, OtherMinutes, UsedMinutes, CompletedMinutes int
	Extra                                                        bool
	Entries                                                      []studySlotEntryV1
}
type studyPlanV1 struct {
	Tasks []studyTaskV1
	Slots []studySlotV1
}
type studySummaryV1 struct {
	Start, End, PeriodID                                                                    string
	CompletedTasks, StudiedDisciplines, StartedSubjects, LearnedSubjects, RemainingSubjects int
}
type bnccRecordV1 struct{ Code, Text, Discipline, Stage, Year, Source, Kind string }
type bnccPageV1 struct {
	Items                       []bnccRecordV1
	Total, Page, Previous, Next int
}
type sharedAgendaEntryV1 struct {
	ID, ClassID, AuthorID                        int64
	Kind, Title, Discipline, Details, Date, Time string
}
type routineCommandV1 struct {
	ChildID                        int64
	Weekday, Minutes, OtherMinutes int
}
type progressCommandV1 struct {
	ChildID, TaskID int64
	Date            string
	Minutes         int
}
type subjectStateCommandV1 struct {
	ChildID, SubjectID int64
	State, Notes       string
}
type noticeCreateCommandV1 struct {
	EnrollmentID, TeacherClassID int64
	Scope, Date, Title, Text     string
}
type noticeTaskCommandV1 struct {
	NoticeID, EnrollmentID                     int64
	SchoolDate, Deadline, Title, Kind, Details string
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func validPageV1(p pageV1) (pageV1, error) {
	if p.Limit == 0 {
		p.Limit = 25
	}
	if p.Limit < 1 || p.Limit > 100 || p.AfterID < 0 {
		return pageV1{}, invalidService("Paginação inválida")
	}
	return p, nil
}

func (s serviceV1) children(p *servicePrincipal, page pageV1) ([]childV1, error) {
	u, err := p.resolveFor(s.app, "filhos.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT f.id,f.nome FROM filhos f WHERE f.id>? AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=f.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil=?)) ORDER BY f.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, u.Role, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []childV1{}
	for rs.Next() {
		var x childV1
		if err = rs.Scan(&x.ID, &x.Name); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) disciplines(p *servicePrincipal, childID int64, page pageV1) ([]disciplineV1, error) {
	u, err := p.resolveFor(s.app, "disciplinas.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 0 {
		return nil, invalidService("Criança inválida")
	}
	rs, err := s.app.db.Query(`SELECT d.id,m.filho,m.id,d.nome,d.professor FROM materias d JOIN matriculas m ON m.id=d.matricula WHERE d.id>? AND (?=0 OR m.filho=?) AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil=?)) ORDER BY d.id LIMIT ?`, page.AfterID, childID, childID, u.ID, u.ID, u.Version, u.Role, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []disciplineV1{}
	for rs.Next() {
		var x disciplineV1
		var teacher sql.NullInt64
		if err = rs.Scan(&x.ID, &x.ChildID, &x.EnrollmentID, &x.Name, &teacher); err != nil {
			return nil, err
		}
		if teacher.Valid {
			id := teacher.Int64
			x.TeacherID = &id
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) agenda(p *servicePrincipal, childID int64, page pageV1) ([]agendaEntryV1, error) {
	u, err := p.resolveFor(s.app, "agenda.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 0 {
		return nil, invalidService("Criança inválida")
	}
	rs, err := s.app.db.Query(`SELECT i.id,m.filho,m.id,d.id,i.materia,i.tipo,i.titulo,i.detalhes,d.data,i.data,i.hora,i.estado FROM agenda i JOIN matriculas m ON m.id=i.matricula JOIN dias d ON d.id=i.dia_id WHERE i.id>? AND i.foto IS NULL AND (?=0 OR m.filho=?) AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil=?)) AND (?=0 OR EXISTS(SELECT 1 FROM integracao_tokens t WHERE t.hash=? AND t.usuario=? AND t.versao=?)) AND (?<>'Professor particular' OR i.tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação','Material a levar')) ORDER BY i.id LIMIT ?`, page.AfterID, childID, childID, u.ID, u.ID, u.Version, u.Role, p.byToken, p.tokenHash[:], u.ID, u.Version, u.Role, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []agendaEntryV1{}
	for rs.Next() {
		var x agendaEntryV1
		var subject sql.NullInt64
		if err = rs.Scan(&x.ID, &x.ChildID, &x.EnrollmentID, &x.DayID, &subject, &x.Kind, &x.Title, &x.Details, &x.SchoolDate, &x.Deadline, &x.Time, &x.State); err != nil {
			return nil, err
		}
		if subject.Valid {
			id := subject.Int64
			x.DisciplineID = &id
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) subjects(p *servicePrincipal, childID int64, page pageV1) ([]subjectV1, error) {
	u, err := p.resolveFor(s.app, "materias.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 1 {
		return nil, invalidService("Selecione uma criança")
	}
	if err = s.app.authorizeChild(u, formatID(childID)); err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT t.id,d.id,m.filho,t.nome,t.situacao,t.observacoes,t.estudado_em,t.aprendido_em FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? AND t.id>? AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY t.id LIMIT ?`, childID, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []subjectV1{}
	for rs.Next() {
		var x subjectV1
		if err = rs.Scan(&x.ID, &x.DisciplineID, &x.ChildID, &x.Name, &x.State, &x.Notes, &x.StudiedAt, &x.LearnedAt); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) studyPlan(p *servicePrincipal, childID int64, now time.Time) (studyPlanV1, error) {
	var result studyPlanV1
	u, err := p.resolveFor(s.app, "planejamento.consultar")
	if err != nil {
		return result, err
	}
	if childID < 1 {
		return result, invalidService("Selecione uma criança")
	}
	plan, err := s.app.queryStudyPlan(u, formatID(childID), now)
	if err != nil {
		return result, err
	}
	result.Tasks = []studyTaskV1{}
	result.Slots = []studySlotV1{}
	for _, t := range plan.Tasks {
		id, e := strconv.ParseInt(t.ID, 10, 64)
		if e != nil {
			return studyPlanV1{}, e
		}
		result.Tasks = append(result.Tasks, studyTaskV1{ID: id, Title: t.Title, Kind: t.Kind, Discipline: t.Subject, SchoolDate: t.SchoolDay, Deadline: t.Deadline, DeadlineTime: t.DeadlineTime, Warning: t.Warning, EstimatedMinutes: t.Minutes, AdvanceDays: t.Advance, CompletedMinutes: t.Done, RemainingMinutes: t.Remaining, Scheduled: t.Scheduled, Overdue: t.Overdue})
	}
	for _, slot := range plan.Slots {
		x := studySlotV1{Date: slot.Date, CapacityMinutes: slot.Capacity, OtherMinutes: slot.Other, UsedMinutes: slot.Used, CompletedMinutes: slot.Done, Extra: slot.Extra, Entries: []studySlotEntryV1{}}
		for _, e := range slot.Entries {
			id, parseErr := strconv.ParseInt(e.ID, 10, 64)
			if parseErr != nil {
				return studyPlanV1{}, parseErr
			}
			x.Entries = append(x.Entries, studySlotEntryV1{TaskID: id, Title: e.Title, Deadline: e.Deadline, Minutes: e.Minutes})
		}
		result.Slots = append(result.Slots, x)
	}
	return result, nil
}

func (s serviceV1) studySummary(p *servicePrincipal, childID int64, period string, now time.Time) (studySummaryV1, error) {
	var result studySummaryV1
	u, err := p.resolveFor(s.app, "acompanhamento.consultar")
	if err != nil {
		return result, err
	}
	if childID < 1 {
		return result, invalidService("Selecione uma criança")
	}
	v, err := s.app.loadStudyOverview(u, formatID(childID), period, now)
	if err != nil {
		return result, err
	}
	return studySummaryV1{Start: v.Start, End: v.End, PeriodID: v.SelectedPeriod, CompletedTasks: v.Finished, StudiedDisciplines: v.DisciplinesStudied, StartedSubjects: v.Studied, LearnedSubjects: v.Learned, RemainingSubjects: v.Remaining}, nil
}

func (s serviceV1) bncc(p *servicePrincipal, q bnccQuery) (bnccPageV1, error) {
	var result bnccPageV1
	u, err := p.resolveFor(s.app, "bncc.consultar")
	if err != nil {
		return result, err
	}
	if err = s.app.authorizeResponsible(u); err != nil {
		return result, err
	}
	data, err := searchBNCC(q)
	if err != nil {
		return result, err
	}
	result = bnccPageV1{Items: []bnccRecordV1{}, Total: data.Total, Page: data.Page, Previous: data.Previous, Next: data.Next}
	for _, x := range data.Items {
		result.Items = append(result.Items, bnccRecordV1{Code: x.Code, Text: x.Text, Discipline: x.Discipline, Stage: x.Stage, Year: x.Year, Source: x.Source, Kind: x.Kind})
	}
	return result, nil
}

func (s serviceV1) notices(p *servicePrincipal, page pageV1) ([]noticeV1, error) {
	u, err := p.resolveFor(s.app, "comunicados.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT c.id,c.escola,c.autor,c.turma,c.recebido_em,c.titulo,c.texto FROM comunicados c WHERE c.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.escola=c.escola AND m.estado='Ativa' AND (c.turma IS NULL OR c.turma=m.turma_id) AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável') OR EXISTS(SELECT 1 FROM turmas t JOIN turma_professor tp ON tp.turma=t.id JOIN usuarios u ON u.id=tp.usuario WHERE t.escola=c.escola AND (c.turma IS NULL OR c.turma=t.id) AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Professor particular')) ORDER BY c.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []noticeV1{}
	for rs.Next() {
		var x noticeV1
		var class sql.NullInt64
		if err = rs.Scan(&x.ID, &x.SchoolID, &x.AuthorID, &class, &x.Received, &x.Title, &x.Text); err != nil {
			return nil, err
		}
		if class.Valid {
			id := class.Int64
			x.ClassID = &id
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) classAgenda(p *servicePrincipal, classID int64, page pageV1) ([]sharedAgendaEntryV1, error) {
	u, err := p.resolveFor(s.app, "turma.agenda")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if classID < 1 {
		return nil, invalidService("Turma inválida")
	}
	if err = s.app.authorizeSharedClass(u, formatID(classID)); err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT i.id,i.turma,i.autor,i.tipo,i.titulo,i.disciplina,i.detalhes,i.data,i.hora FROM agenda_turma i WHERE i.turma=? AND i.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.turma_id=i.turma AND m.estado='Ativa' AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável') OR EXISTS(SELECT 1 FROM turma_professor tp JOIN usuarios u ON u.id=tp.usuario WHERE tp.turma=i.turma AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Professor particular')) ORDER BY i.id LIMIT ?`, classID, page.AfterID, u.ID, u.ID, u.Version, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []sharedAgendaEntryV1{}
	for rs.Next() {
		var x sharedAgendaEntryV1
		if err = rs.Scan(&x.ID, &x.ClassID, &x.AuthorID, &x.Kind, &x.Title, &x.Discipline, &x.Details, &x.Date, &x.Time); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) setRoutine(p *servicePrincipal, c routineCommandV1) error {
	u, err := p.resolveFor(s.app, "planejamento.rotina")
	if err != nil {
		return err
	}
	if c.ChildID < 1 {
		return invalidService("Criança inválida")
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": "rotina", "semana": strconv.Itoa(c.Weekday), "minutos": strconv.Itoa(c.Minutes), "outras": strconv.Itoa(c.OtherMinutes)})
}

func (s serviceV1) recordProgress(p *servicePrincipal, c progressCommandV1) error {
	u, err := p.resolveFor(s.app, "planejamento.progresso")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.TaskID < 1 {
		return invalidService("Criança ou tarefa inválida")
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": "progresso", "tarefa": formatID(c.TaskID), "data": c.Date, "minutos": strconv.Itoa(c.Minutes)})
}

func (s serviceV1) setSubjectState(p *servicePrincipal, c subjectStateCommandV1) error {
	u, err := p.resolveFor(s.app, "materias.situacao")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.SubjectID < 1 {
		return invalidService("Criança ou matéria inválida")
	}
	return s.app.applyAcompanhamento(u, formatID(c.ChildID), commandFields{"acao": "situacao", "materia": formatID(c.SubjectID), "situacao": c.State, "observacoes": c.Notes})
}

func (s serviceV1) createNotice(p *servicePrincipal, c noticeCreateCommandV1) error {
	u, err := p.resolveFor(s.app, "comunicados.criar")
	if err != nil {
		return err
	}
	if c.EnrollmentID < 0 || c.TeacherClassID < 0 {
		return invalidService("Vínculo inválido")
	}
	return s.app.createNotice(u, noticeCommand{Enrollment: formatID(c.EnrollmentID), TeacherClass: formatID(c.TeacherClassID), Scope: c.Scope, Date: c.Date, Title: c.Title, Text: c.Text})
}

func (s serviceV1) updateNotice(p *servicePrincipal, noticeID int64, text string) error {
	u, err := p.resolveFor(s.app, "comunicados.atualizar")
	if err != nil {
		return err
	}
	if noticeID < 1 || noticeID > int64(^uint(0)>>1) {
		return invalidService("Comunicado inválido")
	}
	return s.app.updateNotice(u, int(noticeID), text)
}

func (s serviceV1) noticeTask(p *servicePrincipal, c noticeTaskCommandV1) error {
	u, err := p.resolveFor(s.app, "comunicados.tarefa")
	if err != nil {
		return err
	}
	if c.NoticeID < 1 || c.NoticeID > int64(^uint(0)>>1) || c.EnrollmentID < 1 {
		return invalidService("Comunicado ou matrícula inválidos")
	}
	return s.app.createNoticeTask(u, int(c.NoticeID), noticeTask{Enrollment: formatID(c.EnrollmentID), Day: c.SchoolDate, Deadline: c.Deadline, Title: c.Title, Kind: c.Kind, Details: c.Details})
}
