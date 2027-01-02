package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type periodCommand struct {
	ID, ChildID, EnrollmentID int64
	Name, Start, End          string
	DisciplineIDs             []int64
	ReplaceDisciplines        bool
}

func savePeriodDB(db recordDB, u identity, c periodCommand) (int64, error) {
	name := strings.TrimSpace(c.Name)
	start, e1 := time.Parse(time.DateOnly, c.Start)
	end, e2 := time.Parse(time.DateOnly, c.End)
	if c.ID < 0 || c.ChildID < 1 || c.EnrollmentID < 1 || name == "" || len(name) > 120 || e1 != nil || e2 != nil || start.Format(time.DateOnly) != c.Start || end.Format(time.DateOnly) != c.End || c.Start > c.End || len(c.DisciplineIDs) > 200 {
		return 0, invalidService("Confira a matrícula, o nome e as datas do período")
	}
	if err := authorizeChildDB(db, u, formatID(c.ChildID)); err != nil {
		return 0, err
	}
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM matriculas WHERE id=? AND filho=?)`, c.EnrollmentID, c.ChildID).Scan(&exists); err != nil {
		return 0, err
	}
	if !exists {
		return 0, missingService()
	}
	seen := map[int64]bool{}
	for _, id := range c.DisciplineIDs {
		if id < 1 || seen[id] {
			return 0, invalidService("Disciplinas inválidas ou repetidas")
		}
		seen[id] = true
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM materias WHERE id=? AND matricula=?)`, id, c.EnrollmentID).Scan(&exists); err != nil {
			return 0, err
		}
		if !exists {
			return 0, invalidService("Escolha disciplinas da mesma matrícula")
		}
	}
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM estudo_bimestres WHERE matricula=? AND nome=? AND id<>?)`, c.EnrollmentID, name, c.ID).Scan(&exists); err != nil {
		return 0, err
	}
	if exists {
		return 0, invalidService("Já existe um período com esse nome na matrícula")
	}
	var result sql.Result
	var err error
	if c.ID == 0 {
		result, err = db.Exec(`INSERT INTO estudo_bimestres(matricula,nome,inicio,fim) VALUES(?,?,?,?)`, c.EnrollmentID, name, c.Start, c.End)
		if err != nil {
			return 0, err
		}
		c.ID, err = result.LastInsertId()
		if err != nil {
			return 0, err
		}
	} else {
		result, err = db.Exec(`UPDATE estudo_bimestres SET nome=?,inicio=?,fim=? WHERE id=? AND matricula=?`, name, c.Start, c.End, c.ID, c.EnrollmentID)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return 0, missingService()
		}
	}
	if c.ReplaceDisciplines {
		if _, err = db.Exec(`DELETE FROM estudo_periodo_disciplinas WHERE periodo=?`, c.ID); err != nil {
			return 0, err
		}
		for _, id := range c.DisciplineIDs {
			if _, err = db.Exec(`INSERT INTO estudo_periodo_disciplinas(periodo,disciplina,matricula) VALUES(?,?,?)`, c.ID, id, c.EnrollmentID); err != nil {
				return 0, err
			}
		}
	}
	return c.ID, nil
}

func (a *app) savePeriod(u identity, c periodCommand) (int64, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := savePeriodDB(tx, u, c)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (a *app) savePeriodForm(u identity, child string, r *http.Request) error {
	parse := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	c := periodCommand{ID: parse(r.FormValue("id")), ChildID: parse(child), EnrollmentID: parse(r.FormValue("matricula")), Name: r.FormValue("nome"), Start: r.FormValue("inicio"), End: r.FormValue("fim"), ReplaceDisciplines: true}
	for _, value := range r.PostForm["disciplinas"] {
		c.DisciplineIDs = append(c.DisciplineIDs, parse(value))
	}
	_, err := a.savePeriod(u, c)
	return err
}
