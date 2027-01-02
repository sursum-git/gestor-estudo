package main

import "strconv"

type studyExceptionV1 struct {
	ChildID               int64
	Date                  string
	Minutes, OtherMinutes int
}
type taskPlanV1 struct {
	ChildID, TaskID      int64
	Minutes, AdvanceDays int
	ManualDeadline       string
}
type taskStateV1 struct {
	ChildID, TaskID int64
	Completed       bool
}
type extraLessonV1 struct {
	ChildID, DisciplineID int64
	Date                  string
	Remove                bool
}
type reminderSettingsV1 struct {
	ChildID      int64
	Email        string
	DelayMinutes int
}
type typeDelayV1 struct {
	ChildID      int64
	Kind         string
	DelayMinutes int
	UseDefault   bool
}
type createSubjectV1 struct {
	ChildID, DisciplineID int64
	Name, BNCCCode        string
}
type periodCommandV1 struct {
	ChildID, EnrollmentID, ID int64
	Name, Start, End          string
	DisciplineIDs             []int64
}
type subjectLinkV1 struct{ ChildID, SubjectID, TaskID int64 }
type subjectBNCCV1 struct {
	ChildID, SubjectID int64
	Code               string
}
type sharedItemV1 struct {
	ID, ClassID                                  int64
	Kind, Title, Discipline, Details, Date, Time string
}
type sharedActionV1 struct {
	ClassID, ItemID, EnrollmentID int64
	Action, Reason                string
}

func (s serviceV1) setException(p *servicePrincipal, c studyExceptionV1, remove bool) error {
	u, err := p.resolveFor(s.app, "planejamento.excecao")
	if err != nil {
		return err
	}
	if c.ChildID < 1 {
		return invalidService("Criança inválida")
	}
	action := "excecao"
	if remove {
		action = "remover_excecao"
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": action, "data": c.Date, "minutos": strconv.Itoa(c.Minutes), "outras": strconv.Itoa(c.OtherMinutes)})
}
func (s serviceV1) planTask(p *servicePrincipal, c taskPlanV1) error {
	u, err := p.resolveFor(s.app, "planejamento.tarefa")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.TaskID < 1 {
		return invalidService("Criança ou tarefa inválida")
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": "tarefa", "tarefa": formatID(c.TaskID), "minutos": strconv.Itoa(c.Minutes), "antecedencia": strconv.Itoa(c.AdvanceDays), "prazo_manual": c.ManualDeadline})
}
func (s serviceV1) setTaskState(p *servicePrincipal, c taskStateV1) error {
	u, err := p.resolveFor(s.app, "planejamento.conclusao")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.TaskID < 1 {
		return invalidService("Criança ou tarefa inválida")
	}
	action := "reabrir"
	if c.Completed {
		action = "concluir"
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": action, "tarefa": formatID(c.TaskID)})
}
func (s serviceV1) setExtraLesson(p *servicePrincipal, c extraLessonV1) error {
	u, err := p.resolveFor(s.app, "planejamento.aula_extra")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.DisciplineID < 1 {
		return invalidService("Criança ou disciplina inválida")
	}
	action := "aula_extra"
	if c.Remove {
		action = "remover_aula_extra"
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": action, "materia": formatID(c.DisciplineID), "data": c.Date})
}
func (s serviceV1) setReminderSettings(p *servicePrincipal, c reminderSettingsV1) error {
	u, err := p.resolveFor(s.app, "avisos.configurar")
	if err != nil {
		return err
	}
	if c.ChildID < 1 {
		return invalidService("Criança inválida")
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": "configurar_email", "email": c.Email, "atraso": strconv.Itoa(c.DelayMinutes)})
}
func (s serviceV1) setTypeDelay(p *servicePrincipal, c typeDelayV1) error {
	u, err := p.resolveFor(s.app, "avisos.tipo")
	if err != nil {
		return err
	}
	if c.ChildID < 1 {
		return invalidService("Criança inválida")
	}
	action := "atraso_tipo"
	if c.UseDefault {
		action = "padrao_tipo"
	}
	return s.app.applyPlanning(u, formatID(c.ChildID), commandFields{"acao": action, "tipo": c.Kind, "atraso": strconv.Itoa(c.DelayMinutes)})
}
func (s serviceV1) markAlertRead(p *servicePrincipal, id int64) error {
	u, err := p.resolveFor(s.app, "avisos.ler")
	if err != nil {
		return err
	}
	if id < 1 || id > int64(^uint(0)>>1) {
		return invalidService("Aviso inválido")
	}
	return s.app.markStudyAlertRead(u, int(id))
}
func (s serviceV1) createSubject(p *servicePrincipal, c createSubjectV1) error {
	u, err := p.resolveFor(s.app, "materias.criar")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.DisciplineID < 1 {
		return invalidService("Criança ou disciplina inválida")
	}
	return s.app.applyAcompanhamento(u, formatID(c.ChildID), commandFields{"acao": "materia", "disciplina": formatID(c.DisciplineID), "nome": c.Name, "codigo_bncc": c.BNCCCode})
}
func (s serviceV1) setPeriod(p *servicePrincipal, c periodCommandV1) error {
	u, err := p.resolveFor(s.app, "acompanhamento.periodos.salvar")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.EnrollmentID < 1 || c.ID < 0 {
		return invalidService("Criança, matrícula ou período inválido")
	}
	_, err = s.app.savePeriod(u, periodCommand{ID: c.ID, ChildID: c.ChildID, EnrollmentID: c.EnrollmentID, Name: c.Name, Start: c.Start, End: c.End, DisciplineIDs: c.DisciplineIDs, ReplaceDisciplines: c.DisciplineIDs != nil})
	return err
}
func (s serviceV1) associateBNCC(p *servicePrincipal, c subjectBNCCV1) error {
	u, err := p.resolveFor(s.app, "materias.bncc")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.SubjectID < 1 {
		return invalidService("Criança ou matéria inválida")
	}
	return s.app.applyAcompanhamento(u, formatID(c.ChildID), commandFields{"acao": "referencia_bncc", "materia": formatID(c.SubjectID), "codigo": c.Code})
}
func (s serviceV1) linkSubjectTask(p *servicePrincipal, c subjectLinkV1) error {
	u, err := p.resolveFor(s.app, "materias.tarefa")
	if err != nil {
		return err
	}
	if c.ChildID < 1 || c.SubjectID < 1 || c.TaskID < 1 {
		return invalidService("Criança, matéria ou tarefa inválida")
	}
	return s.app.applyAcompanhamento(u, formatID(c.ChildID), commandFields{"acao": "vincular", "materia": formatID(c.SubjectID), "tarefa": formatID(c.TaskID)})
}
func (s serviceV1) shareSubject(p *servicePrincipal, childID, subjectID int64) error {
	u, err := p.resolveFor(s.app, "materias.compartilhar")
	if err != nil {
		return err
	}
	if childID < 1 || subjectID < 1 {
		return invalidService("Criança ou matéria inválida")
	}
	return s.app.applyAcompanhamento(u, formatID(childID), commandFields{"acao": "compartilhar", "materia": formatID(subjectID)})
}
func (s serviceV1) copySubject(p *servicePrincipal, childID, disciplineID, catalogID int64) error {
	u, err := p.resolveFor(s.app, "materias.copiar")
	if err != nil {
		return err
	}
	if childID < 1 || disciplineID < 1 || catalogID < 1 {
		return invalidService("Criança, disciplina ou catálogo inválido")
	}
	return s.app.applyAcompanhamento(u, formatID(childID), commandFields{"acao": "copiar_materia", "disciplina": formatID(disciplineID), "catalogo": formatID(catalogID)})
}
func (s serviceV1) saveShared(p *servicePrincipal, c sharedItemV1) error {
	u, err := p.resolveFor(s.app, "turma.salvar")
	if err != nil {
		return err
	}
	if c.ClassID < 1 || c.ID < 0 {
		return invalidService("Turma ou item inválido")
	}
	return s.app.saveSharedItem(u, sharedItemCommand{Item: c.ID, Class: formatID(c.ClassID), Kind: c.Kind, Title: c.Title, Subject: c.Discipline, Details: c.Details, Date: c.Date, Time: c.Time})
}
func (s serviceV1) sharedAction(p *servicePrincipal, c sharedActionV1) error {
	u, err := p.resolveFor(s.app, "turma.acao")
	if err != nil {
		return err
	}
	if c.ClassID < 1 || c.ItemID < 1 {
		return invalidService("Turma ou item inválido")
	}
	detail := ""
	switch c.Action {
	case "sinalizar":
		detail = c.Reason
	case "copiar":
		if c.EnrollmentID < 1 {
			return invalidService("Matrícula inválida")
		}
		detail = formatID(c.EnrollmentID)
	case "ler", "resolver", "confirmar":
	default:
		return invalidService("Ação inválida")
	}
	return s.app.applySharedAction(u, formatID(c.ClassID), c.Action, formatID(c.ItemID), detail)
}
func (s serviceV1) addNoticeImage(p *servicePrincipal, noticeID int64, data []byte) error {
	u, err := p.resolveFor(s.app, "comunicados.anexar")
	if err != nil {
		return err
	}
	if noticeID < 1 || noticeID > int64(^uint(0)>>1) {
		return invalidService("Comunicado inválido")
	}
	return s.app.saveNoticeImage(u, int(noticeID), data)
}
