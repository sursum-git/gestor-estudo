package main

import (
	"database/sql"
	"time"
)

type studyPlan struct {
	Subjects, Exceptions, ExtraLessons, Completed []row
	Tasks, Reminders, Overdue                     []planTask
	Week                                          []planWeek
	Slots                                         []planSlot
}

func (a *app) queryStudyPlan(u identity, child string, now time.Time) (studyPlan, error) {
	var result studyPlan
	tx, err := a.db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, child); err != nil {
		return result, err
	}
	result, err = queryStudyPlanDB(tx, child, now)
	if err != nil {
		return result, err
	}
	if err = tx.Commit(); err != nil {
		return studyPlan{}, err
	}
	return result, nil
}

func queryStudyPlanDB(db recordDB, child string, now time.Time) (studyPlan, error) {
	var result studyPlan
	v := planningPage{Child: child}
	if err := loadPlanningDB(db, &v, now); err != nil {
		return result, err
	}
	result = studyPlan{Subjects: v.Subjects, Exceptions: v.Exceptions, ExtraLessons: v.ExtraLessons, Completed: v.Completed, Tasks: v.Tasks, Reminders: v.Reminders, Overdue: v.Overdue, Week: v.Week, Slots: v.Slots}
	return result, nil
}

type studyAlertSettings struct {
	Email                  string
	Delay                  int
	SMTPReady, MailFailure bool
	TypeDelays             []typeDelay
}

func (a *app) queryStudyAlertSettings(u identity) (studyAlertSettings, error) {
	v := studyAlertSettings{Delay: 1440, SMTPReady: readSMTPConfig().configured()}
	tx, err := a.db.Begin()
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	if err := authorizeResponsibleDB(tx, u); err != nil {
		return v, err
	}
	err = tx.QueryRow(`SELECT email,atraso_min FROM estudo_config_aviso WHERE usuario=?`, u.ID).Scan(&v.Email, &v.Delay)
	if err != nil && err != sql.ErrNoRows {
		return v, err
	}
	for _, kind := range plannedTaskTypes {
		entry := typeDelay{Type: kind, Minutes: v.Delay}
		e := tx.QueryRow(`SELECT atraso_min FROM estudo_config_tipo WHERE usuario=? AND tipo=?`, u.ID, kind).Scan(&entry.Minutes)
		if e == nil {
			entry.Custom = true
		} else if e != sql.ErrNoRows {
			return v, e
		}
		v.TypeDelays = append(v.TypeDelays, entry)
	}
	err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM estudo_avisos WHERE usuario=? AND ativo=1 AND lido_em='' AND enviado_em='' AND tentativa_em<>'')`, u.ID).Scan(&v.MailFailure)
	if err != nil {
		return v, err
	}
	if err = tx.Commit(); err != nil {
		return studyAlertSettings{}, err
	}
	return v, nil
}
