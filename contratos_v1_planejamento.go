package main

import "time"

type reminderTypeV1 struct {
	Kind         string
	DelayMinutes int
	Custom       bool
}
type reminderSettingsResultV1 struct {
	Email                  string
	DelayMinutes           int
	SMTPReady, MailFailure bool
	Types                  []reminderTypeV1
}
type weeklyCapacityV1 struct{ Weekday, Minutes, OtherMinutes int }
type capacityExceptionV1 struct {
	Date                  string
	Minutes, OtherMinutes int
}
type extraLessonRecordV1 struct {
	DisciplineID int64
	Date         string
}
type studyRulesV1 struct {
	Routine      []weeklyCapacityV1
	Exceptions   []capacityExceptionV1
	ExtraLessons []extraLessonRecordV1
}

func (s serviceV1) reminderSettings(p *servicePrincipal) (reminderSettingsResultV1, error) {
	u, err := p.resolveFor(s.app, "avisos.configuracao")
	if err != nil {
		return reminderSettingsResultV1{}, err
	}
	v, err := s.app.queryStudyAlertSettings(u)
	if err != nil {
		return reminderSettingsResultV1{}, err
	}
	out := reminderSettingsResultV1{Email: v.Email, DelayMinutes: v.Delay, SMTPReady: v.SMTPReady, MailFailure: v.MailFailure, Types: []reminderTypeV1{}}
	for _, x := range v.TypeDelays {
		out.Types = append(out.Types, reminderTypeV1{Kind: x.Type, DelayMinutes: x.Minutes, Custom: x.Custom})
	}
	return out, nil
}

// O intervalo limitado evita respostas ilimitadas para regras por data.
func (s serviceV1) studyRules(p *servicePrincipal, childID int64, start, end string) (studyRulesV1, error) {
	var out studyRulesV1
	u, err := p.resolveFor(s.app, "planejamento.regras")
	if err != nil {
		return out, err
	}
	first, e1 := time.Parse(time.DateOnly, start)
	last, e2 := time.Parse(time.DateOnly, end)
	if childID < 1 || e1 != nil || e2 != nil || last.Before(first) || last.Sub(first) > 366*24*time.Hour {
		return out, invalidService("Intervalo inválido")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, formatID(childID)); err != nil {
		return out, err
	}
	out = studyRulesV1{Routine: []weeklyCapacityV1{}, Exceptions: []capacityExceptionV1{}, ExtraLessons: []extraLessonRecordV1{}}
	rs, err := tx.Query(`SELECT dia,minutos,outras FROM estudo_rotina WHERE filho=? ORDER BY dia`, childID)
	if err != nil {
		return out, err
	}
	for rs.Next() {
		var x weeklyCapacityV1
		if err = rs.Scan(&x.Weekday, &x.Minutes, &x.OtherMinutes); err != nil {
			rs.Close()
			return out, err
		}
		out.Routine = append(out.Routine, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return out, err
	}
	if err = rs.Close(); err != nil {
		return out, err
	}
	rs, err = tx.Query(`SELECT data,minutos,outras FROM estudo_excecao WHERE filho=? AND data BETWEEN ? AND ? ORDER BY data`, childID, start, end)
	if err != nil {
		return out, err
	}
	for rs.Next() {
		var x capacityExceptionV1
		if err = rs.Scan(&x.Date, &x.Minutes, &x.OtherMinutes); err != nil {
			rs.Close()
			return out, err
		}
		out.Exceptions = append(out.Exceptions, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return out, err
	}
	if err = rs.Close(); err != nil {
		return out, err
	}
	rs, err = tx.Query(`SELECT a.materia,a.data FROM estudo_aulas_extra a JOIN materias d ON d.id=a.materia JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? AND a.data BETWEEN ? AND ? ORDER BY a.data,a.materia LIMIT 1001`, childID, start, end)
	if err != nil {
		return out, err
	}
	for rs.Next() {
		var x extraLessonRecordV1
		if err = rs.Scan(&x.DisciplineID, &x.Date); err != nil {
			rs.Close()
			return out, err
		}
		out.ExtraLessons = append(out.ExtraLessons, x)
	}
	if err = rs.Err(); err != nil {
		rs.Close()
		return out, err
	}
	if err = rs.Close(); err != nil {
		return out, err
	}
	if len(out.ExtraLessons) > 1000 {
		return studyRulesV1{}, invalidService("Intervalo contém aulas extras demais; reduza o período")
	}
	if err = tx.Commit(); err != nil {
		return studyRulesV1{}, err
	}
	return out, nil
}
