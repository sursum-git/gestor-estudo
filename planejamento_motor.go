package main

import "time"

func (a *app) loadPlanning(v *planningPage, now time.Time) error {
	return loadPlanningDB(a.db, v, now)
}

func loadPlanningDB(db recordDB, v *planningPage, now time.Time) error {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	weekly := map[time.Weekday]studyDay{}
	exceptions := map[string]studyDay{}
	rs, err := db.Query(`SELECT dia,minutos,outras FROM estudo_rotina WHERE filho=?`, v.Child)
	if err != nil {
		return err
	}
	for rs.Next() {
		var d, total, other int
		if err = rs.Scan(&d, &total, &other); err != nil {
			rs.Close()
			return err
		}
		weekly[time.Weekday(d)] = studyDay{Total: total, Other: other}
	}
	err = rs.Err()
	rs.Close()
	if err != nil {
		return err
	}
	rs, err = db.Query(`SELECT data,minutos,outras FROM estudo_excecao WHERE filho=?`, v.Child)
	if err != nil {
		return err
	}
	for rs.Next() {
		var d string
		var total, other int
		if err = rs.Scan(&d, &total, &other); err != nil {
			rs.Close()
			return err
		}
		exceptions[d] = studyDay{Total: total, Other: other}
	}
	err = rs.Err()
	rs.Close()
	if err != nil {
		return err
	}
	doneByDate := map[string]int{}
	rs, err = db.Query(`SELECT p.data,SUM(p.minutos) FROM estudo_progresso p JOIN agenda i ON i.id=p.agenda JOIN matriculas m ON m.id=i.matricula WHERE m.filho=? AND p.data>=? GROUP BY p.data`, v.Child, today.Format(time.DateOnly))
	if err != nil {
		return err
	}
	for rs.Next() {
		var date string
		var done int
		if err = rs.Scan(&date, &done); err != nil {
			rs.Close()
			return err
		}
		doneByDate[date] = done
	}
	err = rs.Err()
	rs.Close()
	if err != nil {
		return err
	}
	for _, day := range []int{1, 2, 3, 4, 5, 6, 0} {
		c := weekly[time.Weekday(day)]
		label := []string{"Domingo", "Segunda-feira", "Terça-feira", "Quarta-feira", "Quinta-feira", "Sexta-feira", "Sábado"}[day]
		v.Week = append(v.Week, planWeek{day, label, c.Total, c.Other})
	}
	v.Exceptions, err = listFrom(db, `SELECT data,CAST(minutos AS TEXT),CAST(outras AS TEXT) FROM estudo_excecao WHERE filho=? AND data>=? ORDER BY data`, v.Child, today.Format(time.DateOnly))
	if err != nil {
		return err
	}
	v.ExtraLessons, err = listFrom(db, `SELECT t.id,t.nome,e.data FROM estudo_aulas_extra e JOIN materias t ON t.id=e.materia JOIN matriculas m ON m.id=t.matricula WHERE m.filho=? AND e.data>=? ORDER BY e.data`, v.Child, today.Format(time.DateOnly))
	if err != nil {
		return err
	}
	v.Completed, err = listFrom(db, `SELECT i.id,i.titulo FROM agenda i JOIN matriculas m ON m.id=i.matricula WHERE m.filho=? AND i.estado='Concluído' AND i.tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação') ORDER BY i.id DESC LIMIT 20`, v.Child)
	if err != nil {
		return err
	}
	v.Subjects, err = listFrom(db, `SELECT t.id,t.nome || ' — ' || v.descricao FROM materias t JOIN matriculas m ON m.id=t.matricula JOIN vinculos v ON v.id=m.id WHERE m.filho=? ORDER BY t.nome`, v.Child)
	if err != nil {
		return err
	}
	rs, err = db.Query(`SELECT i.id,i.titulo,i.tipo,coalesce(t.nome,''),d.data,coalesce(i.data,''),coalesce(i.hora,''),coalesce(p.prazo_manual,''),coalesce(p.minutos,0),coalesce(p.antecedencia,1),coalesce((SELECT SUM(pr.minutos) FROM estudo_progresso pr WHERE pr.agenda=i.id),0),coalesce(i.materia,0) FROM agenda i JOIN matriculas m ON m.id=i.matricula JOIN dias d ON d.id=i.dia_id LEFT JOIN materias t ON t.id=i.materia LEFT JOIN estudo_tarefas p ON p.agenda=i.id WHERE m.filho=? AND i.estado IN ('Pendente','Em andamento') AND i.tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação') ORDER BY i.id`, v.Child)
	if err != nil {
		return err
	}
	type taskSubject struct {
		task    planTask
		subject int
	}
	var list []taskSubject
	for rs.Next() {
		var x taskSubject
		if err = rs.Scan(&x.task.ID, &x.task.Title, &x.task.Kind, &x.task.Subject, &x.task.SchoolDay, &x.task.Deadline, &x.task.DeadlineTime, &x.task.Manual, &x.task.Minutes, &x.task.Advance, &x.task.Done, &x.subject); err != nil {
			rs.Close()
			return err
		}
		list = append(list, x)
	}
	err = rs.Err()
	rs.Close()
	if err != nil {
		return err
	}
	for _, x := range list {
		t := x.task
		if t.Manual != "" {
			t.Deadline = t.Manual
		} else if t.Kind == "Lição de casa" && t.Deadline == "" && x.subject != 0 {
			start, e := time.ParseInLocation(time.DateOnly, t.SchoolDay, now.Location())
			if e == nil {
				lesson, ok, e := findNextLessonDB(db, x.subject, start, true)
				if e != nil {
					return e
				}
				if ok {
					t.Deadline = lesson.date.Format(time.DateOnly)
				}
			}
		}
		if t.Deadline == "" {
			t.Warning = "Informe o prazo ou cadastre a disciplina e sua próxima aula."
		} else if t.Minutes == 0 {
			t.Warning = "Configure a duração para incluir no planejamento."
		}
		v.Tasks = append(v.Tasks, t)
	}
	v.Tasks, v.Slots = allocateStudy(today, v.Tasks, func(d time.Time) studyDay {
		key := d.Format(time.DateOnly)
		x, ok := exceptions[key]
		if !ok {
			x = weekly[d.Weekday()]
		}
		x.Done = doneByDate[key]
		return x
	})
	for i := range v.Tasks {
		t := &v.Tasks[i]
		if t.SchoolDay > today.Format(time.DateOnly) || t.Deadline == "" {
			continue
		}
		d, e := time.ParseInLocation(time.DateOnly, t.Deadline, now.Location())
		if e != nil {
			continue
		}
		t.Overdue = studyTaskOverdue(t.Deadline, t.DeadlineTime, now)
		if t.Overdue {
			t.Warning = "Prazo vencido. Se a entrega foi remarcada, corrija a data; caso contrário, conclua a tarefa."
			v.Overdue = append(v.Overdue, *t)
		}
		if !today.Before(d.AddDate(0, 0, -t.Advance)) {
			v.Reminders = append(v.Reminders, *t)
		}
	}
	return nil
}
