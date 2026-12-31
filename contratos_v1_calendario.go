package main

import "time"

type calendarCommandV1 struct {
	Scope                   string
	TargetID                int64
	Date, Kind, Description string
	Remove                  bool
}
type calendarStatusV1 struct{ Date, Kind string }

func (s serviceV1) saveCalendar(p *servicePrincipal, c calendarCommandV1) error {
	u, err := p.resolveFor(s.app, "calendario.gravar")
	if err != nil {
		return err
	}
	return s.app.saveCalendar(u, calendarCommand{Scope: c.Scope, Target: formatID(c.TargetID), Date: c.Date, Kind: c.Kind, Description: c.Description, Remove: c.Remove})
}

func (s serviceV1) calendarStatus(p *servicePrincipal, childID, enrollmentID int64, date string) (calendarStatusV1, error) {
	out := calendarStatusV1{Date: date}
	u, err := p.resolveFor(s.app, "calendario.consultar")
	if err != nil {
		return out, err
	}
	d, e := time.Parse(time.DateOnly, date)
	if childID < 1 || enrollmentID < 1 || e != nil || d.Format(time.DateOnly) != date {
		return out, invalidService("Matrícula ou data inválida.")
	}
	tx, err := s.app.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, formatID(childID)); err != nil {
		return out, err
	}
	var ok bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas WHERE id=? AND filho=?)`, enrollmentID, childID).Scan(&ok); err != nil {
		return out, err
	}
	if !ok {
		return out, missingService()
	}
	out.Kind, err = calendarStatusDB(tx, int(enrollmentID), date)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return calendarStatusV1{}, err
	}
	return out, nil
}
