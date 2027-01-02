package main

import (
	"sort"
	"strconv"
	"time"
)

type studyOverview struct {
	Start, End, SelectedPeriod                                                       string
	Enrollments, Disciplines, CatalogItems, Subjects, Tasks, Periods, Pending, Exams []row
	Finished, DisciplinesStudied, Studied, Learned, Remaining                        int
	PeriodViews                                                                      []periodView
}

type periodDisciplineView struct {
	ID, Name string
	Selected bool
}
type periodView struct {
	ID, Name, Label, Start, End, EnrollmentID string
	Disciplines                               []periodDisciplineView
}

func (a *app) loadStudyOverview(u identity, child, period string, now time.Time) (studyOverview, error) {
	var result studyOverview
	tx, err := a.db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, child); err != nil {
		return result, err
	}
	result.Enrollments, err = listFrom(tx, `SELECT id,descricao FROM vinculos WHERE id IN (SELECT id FROM matriculas WHERE filho=?) ORDER BY descricao`, child)
	if err != nil {
		return result, err
	}
	result.Disciplines, err = listFrom(tx, `SELECT d.id,d.nome||' · '||v.descricao,CAST(m.id AS TEXT) FROM materias d JOIN matriculas m ON m.id=d.matricula JOIN vinculos v ON v.id=m.id WHERE m.filho=? ORDER BY d.nome`, child)
	if err != nil {
		return result, err
	}
	result.CatalogItems, err = listFrom(tx, `SELECT c.id,c.nome,d.nome,CAST(d.id AS TEXT),v.descricao FROM estudo_catalogo_materias c JOIN matriculas m ON m.turma_id=c.turma AND coalesce(m.turno,'')=c.turno JOIN materias d ON d.matricula=m.id AND d.nome=c.disciplina COLLATE NOCASE JOIN vinculos v ON v.id=m.id WHERE m.filho=? AND m.estado='Ativa' AND NOT EXISTS (SELECT 1 FROM estudo_materias x WHERE x.disciplina=d.id AND x.nome=c.nome COLLATE NOCASE) ORDER BY d.nome,c.nome`, child)
	if err != nil {
		return result, err
	}
	result.Subjects, err = listFrom(tx, `SELECT t.id,t.nome,d.nome,t.situacao,t.observacoes,coalesce((SELECT group_concat(i.titulo, ', ') FROM estudo_materia_tarefa x JOIN agenda i ON i.id=x.tarefa WHERE x.materia=t.id),''),coalesce((SELECT group_concat(codigo, ', ') FROM estudo_materia_bncc x WHERE x.materia=t.id),''),CAST(d.id AS TEXT) FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? ORDER BY d.nome,t.nome`, child)
	if err != nil {
		return result, err
	}
	result.Tasks, err = listFrom(tx, `SELECT i.id,i.titulo||' · '||coalesce(d.nome,'Sem disciplina'),CAST(coalesce(i.materia,0) AS TEXT) FROM agenda i JOIN matriculas m ON m.id=i.matricula LEFT JOIN materias d ON d.id=i.materia WHERE m.filho=? AND i.tipo<>'Foto da agenda' ORDER BY i.id DESC LIMIT 200`, child)
	if err != nil {
		return result, err
	}
	result.Periods, err = listFrom(tx, `SELECT b.id,b.nome||' · '||v.descricao,b.inicio,b.fim,CAST(m.id AS TEXT),b.nome FROM estudo_bimestres b JOIN matriculas m ON m.id=b.matricula JOIN vinculos v ON v.id=m.id WHERE m.filho=? ORDER BY b.inicio DESC`, child)
	if err != nil {
		return result, err
	}

	links, err := listFrom(tx, `SELECT pd.periodo,CAST(pd.disciplina AS TEXT) FROM estudo_periodo_disciplinas pd JOIN matriculas m ON m.id=pd.matricula WHERE m.filho=?`, child)
	if err != nil {
		return result, err
	}
	for _, p := range result.Periods {
		view := periodView{ID: p.ID, Label: p.Cells[0], Start: p.Cells[1], End: p.Cells[2], EnrollmentID: p.Cells[3], Name: p.Cells[4]}
		for _, d := range result.Disciplines {
			if d.Cells[1] != view.EnrollmentID {
				continue
			}
			selected := false
			for _, link := range links {
				if link.ID == p.ID && link.Cells[0] == d.ID {
					selected = true
					break
				}
			}
			view.Disciplines = append(view.Disciplines, periodDisciplineView{ID: d.ID, Name: d.Cells[0], Selected: selected})
		}
		result.PeriodViews = append(result.PeriodViews, view)
	}

	result.Start = now.Format("2006-01") + "-01"
	result.End = now.AddDate(0, 1, -now.Day()).Format(time.DateOnly)
	periodEnrollment := ""
	if id, e := strconv.Atoi(period); e == nil {
		found := false
		for _, p := range result.Periods {
			if p.ID == strconv.Itoa(id) {
				result.Start = p.Cells[1]
				result.End = p.Cells[2]
				periodEnrollment = p.Cells[3]
				result.SelectedPeriod = p.ID
				found = true
				break
			}
		}
		if !found {
			return result, missingService()
		}
	}
	if err = tx.QueryRow(`SELECT count(DISTINCT c.tarefa) FROM estudo_conclusoes c JOIN agenda i ON i.id=c.tarefa JOIN matriculas m ON m.id=i.matricula WHERE m.filho=? AND (?='' OR m.id=?) AND i.estado='Concluído' AND c.data BETWEEN ? AND ? AND (?='' OR NOT EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=?) OR EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=? AND disciplina=i.materia))`, child, periodEnrollment, periodEnrollment, result.Start, result.End, result.SelectedPeriod, result.SelectedPeriod, result.SelectedPeriod).Scan(&result.Finished); err != nil {
		return result, err
	}
	if err = tx.QueryRow(`SELECT count(DISTINCT disciplina) FROM (
		 SELECT i.materia AS disciplina FROM agenda i JOIN matriculas m ON m.id=i.matricula WHERE m.filho=? AND (?='' OR m.id=?) AND i.materia IS NOT NULL AND (?='' OR NOT EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=?) OR EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=? AND disciplina=i.materia)) AND (EXISTS(SELECT 1 FROM estudo_progresso p WHERE p.agenda=i.id AND p.minutos>0 AND p.data BETWEEN ? AND ?) OR EXISTS(SELECT 1 FROM estudo_conclusoes c WHERE c.tarefa=i.id AND c.data BETWEEN ? AND ?))
		 UNION SELECT d.id FROM estudo_materia_eventos e JOIN estudo_materias t ON t.id=e.materia JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? AND (?='' OR m.id=?) AND e.data BETWEEN ? AND ? AND (?='' OR NOT EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=?) OR EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=? AND disciplina=d.id))
		)`, child, periodEnrollment, periodEnrollment, result.SelectedPeriod, result.SelectedPeriod, result.SelectedPeriod, result.Start, result.End, result.Start, result.End, child, periodEnrollment, periodEnrollment, result.Start, result.End, result.SelectedPeriod, result.SelectedPeriod, result.SelectedPeriod).Scan(&result.DisciplinesStudied); err != nil {
		return result, err
	}
	if err = tx.QueryRow(`SELECT count(DISTINCT CASE WHEN e.situacao IN ('Em estudo','Estudada','Aprendida') AND e.data BETWEEN ? AND ? THEN t.id END),count(DISTINCT CASE WHEN e.situacao='Aprendida' AND e.data BETWEEN ? AND ? THEN t.id END),count(DISTINCT CASE WHEN t.situacao<>'Aprendida' THEN t.id END) FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula LEFT JOIN estudo_materia_eventos e ON e.materia=t.id WHERE m.filho=? AND (?='' OR m.id=?) AND (?='' OR NOT EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=?) OR EXISTS(SELECT 1 FROM estudo_periodo_disciplinas WHERE periodo=? AND disciplina=d.id))`, result.Start, result.End, result.Start, result.End, child, periodEnrollment, periodEnrollment, result.SelectedPeriod, result.SelectedPeriod, result.SelectedPeriod).Scan(&result.Studied, &result.Learned, &result.Remaining); err != nil {
		return result, err
	}
	result.Pending, err = listFrom(tx, `SELECT i.id,i.titulo,coalesce(i.data,''),coalesce(d.nome,''),i.tipo FROM agenda i JOIN matriculas m ON m.id=i.matricula LEFT JOIN materias d ON d.id=i.materia WHERE m.filho=? AND i.estado IN ('Pendente','Em andamento') AND i.tipo<>'Foto da agenda' ORDER BY i.id DESC`, child)
	if err != nil {
		return result, err
	}
	plan, err := queryStudyPlanDB(tx, child, now)
	if err != nil {
		return result, err
	}
	deadlines := map[string]string{}
	for _, task := range plan.Tasks {
		deadlines[task.ID] = task.Deadline
	}
	for i := range result.Pending {
		if deadline, ok := deadlines[result.Pending[i].ID]; ok {
			result.Pending[i].Cells[1] = deadline
		}
	}
	sort.SliceStable(result.Pending, func(i, j int) bool {
		a, b := result.Pending[i].Cells[1], result.Pending[j].Cells[1]
		if a == "" {
			return false
		}
		if b == "" {
			return true
		}
		return a < b
	})
	if len(result.Pending) > 30 {
		result.Pending = result.Pending[:30]
	}
	result.Exams, err = listFrom(tx, `SELECT i.id,i.titulo,coalesce(i.data,''),coalesce(d.nome,'') FROM agenda i JOIN matriculas m ON m.id=i.matricula LEFT JOIN materias d ON d.id=i.materia WHERE m.filho=? AND i.tipo='Prova ou avaliação' AND i.estado IN ('Pendente','Em andamento') AND (i.data='' OR i.data>=?) ORDER BY i.data LIMIT 10`, child, now.Format(time.DateOnly))
	if err != nil {
		return result, err
	}
	if err = tx.Commit(); err != nil {
		return studyOverview{}, err
	}
	return result, nil
}
