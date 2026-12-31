package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCalendarioPorCursoEPrivacidadeIndividual(t *testing.T) {
	a := calendarFixture(t)
	admin := identity{Role: "Administrador"}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	_, err := a.db.Exec(`INSERT INTO cursos(escola,nome) VALUES(1,'Fundamental'),(1,'Idiomas'),(2,'Fundamental'); UPDATE matriculas SET curso=1 WHERE id IN (1,2); UPDATE matriculas SET curso=3 WHERE id=3;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET curso=3 WHERE id=1`); err == nil {
		t.Fatal("curso de outra escola aceito")
	}
	if _, err = a.db.Exec(`UPDATE cursos SET escola=2 WHERE id=1`); err == nil {
		t.Fatal("curso vinculado mudou de escola")
	}
	if err = a.saveCalendar(admin, calendarCommand{Scope: "escola", Target: "1", Date: "2027-02-01", Kind: "Não letivo", Description: "Feriado geral"}); err != nil {
		t.Fatal(err)
	}
	if err = a.saveCalendar(admin, calendarCommand{Scope: "curso", Target: "1", Date: "2027-02-01", Kind: "Letivo", Description: "Aula do curso"}); err != nil {
		t.Fatal(err)
	}
	if err = a.saveCalendar(ana, calendarCommand{Scope: "curso", Target: "1", Date: "2027-02-01", Kind: "Não letivo"}); err == nil {
		t.Fatal("responsável alterou calendário compartilhado")
	}
	for _, id := range []int{1, 2} {
		kind, e := calendarStatusDB(a.db, id, "2027-02-01")
		if e != nil || kind != "Letivo" {
			t.Fatalf("curso não prevaleceu para %d: %q %v", id, kind, e)
		}
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET curso=2 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if kind, e := calendarStatusDB(a.db, 2, "2027-02-01"); e != nil || kind != "Não letivo" {
		t.Fatal("outro curso da escola recebeu data incorreta")
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET curso=1 WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if kind, e := calendarStatusDB(a.db, 3, "2027-02-01"); e != nil || kind != "" {
		t.Fatal("curso vazou para outra escola")
	}
	if err = a.saveCalendar(ana, calendarCommand{Scope: "pessoal", Target: "2", Date: "2027-02-01", Kind: "Compromisso pessoal", Description: "Privado"}); err == nil {
		t.Fatal("responsável alterou compromisso de outra família")
	}
	if err = a.saveCalendar(ana, calendarCommand{Scope: "pessoal", Target: "1", Date: "2027-02-01", Kind: "Compromisso pessoal", Description: "Consulta privada"}); err != nil {
		t.Fatal(err)
	}
	if kind, e := calendarStatusDB(a.db, 1, "2027-02-01"); e != nil || kind != "Letivo" {
		t.Fatal("compromisso pessoal alterou calendário escolar")
	}
	lesson, ok, e := a.findNextLesson(1, time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC), true)
	if e != nil || !ok || lesson.date.Format(time.DateOnly) != "2027-02-01" {
		t.Fatal("compromisso pessoal alterou a data da aula")
	}
	if err = a.saveCalendar(admin, calendarCommand{Scope: "curso", Target: "1", Date: "2027-02-08", Kind: "Não letivo"}); err != nil {
		t.Fatal(err)
	}
	lesson, ok, e = a.findNextLesson(1, time.Date(2027, 2, 7, 12, 0, 0, 0, time.UTC), true)
	if e != nil || !ok || lesson.date.Format(time.DateOnly) != "2027-02-15" {
		t.Fatal("data não letiva do curso não suspendeu aula semanal")
	}
	req := httptest.NewRequest("GET", "/calendario", nil)
	req.AddCookie(&http.Cookie{Name: "sessao", Value: "bruno"})
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Aula do curso") || strings.Contains(w.Body.String(), "Consulta privada") {
		t.Fatalf("visibilidade entre famílias: %d %s", w.Code, w.Body.String())
	}
	if err = a.saveCalendar(ana, calendarCommand{Scope: "matricula", Target: "1", Date: "2027-02-01", Kind: "Não letivo"}); err != nil {
		t.Fatal(err)
	}
	if kind, e := calendarStatusDB(a.db, 1, "2027-02-01"); e != nil || kind != "Não letivo" {
		t.Fatal("exceção legada não preservada")
	}
	if kind, e := calendarStatusDB(a.db, 2, "2027-02-01"); e != nil || kind != "Letivo" {
		t.Fatal("exceção legada afetou outra matrícula")
	}
	if err = a.saveCalendar(bruno, calendarCommand{Scope: "pessoal", Target: "2", Date: "2027-02-01", Kind: "Ausência", Description: "Ausência particular"}); err != nil {
		t.Fatal(err)
	}
	a.sessions["admin"] = session{User: admin, Expires: time.Now().Add(time.Hour)}
	p, e := a.principalFromSession("admin")
	if e != nil {
		t.Fatal(e)
	}
	s := serviceV1{app: a}
	parent, e := a.principalFromSession("ana")
	if e != nil {
		t.Fatal(e)
	}
	if rows, e := s.courses(parent, pageV1{}); e != nil || len(rows) != 1 || rows[0].Name != "Fundamental" {
		t.Fatalf("cursos da família: %#v %v", rows, e)
	}
	if _, e = s.saveCourse(parent, courseWriteV1{SchoolID: 1, Name: "Não autorizado"}); e == nil {
		t.Fatal("responsável cadastrou curso")
	}
	if _, e = s.saveEnrollment(p, enrollmentWriteV1{ID: 1, ChildID: 1, SchoolID: 1, SchoolYearID: 1, Level: "4", Class: "A", State: "Ativa", Start: "2027-01-01"}); e != nil {
		t.Fatal(e)
	}
	var linked int
	if e = a.db.QueryRow(`SELECT curso FROM matriculas WHERE id=1`).Scan(&linked); e != nil || linked != 1 {
		t.Fatal("edição legada apagou o curso")
	}
}

func TestCursoMigracaoPreservaMatricula(t *testing.T) {
	db, err := sql.Open("sqlite3", t.TempDir()+"/legacy.db?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE escolas(id INTEGER PRIMARY KEY); CREATE TABLE cursos(id INTEGER PRIMARY KEY,escola INTEGER NOT NULL REFERENCES escolas(id),nome TEXT NOT NULL); CREATE TABLE matriculas(id INTEGER PRIMARY KEY,escola INTEGER NOT NULL REFERENCES escolas(id)); INSERT INTO escolas VALUES(1); INSERT INTO matriculas(id,escola) VALUES(7,1);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrateCourses(db); err != nil {
		t.Fatal(err)
	}
	var existing any
	var school int
	if err = db.QueryRow(`SELECT escola,curso FROM matriculas WHERE id=7`).Scan(&school, &existing); err != nil || school != 1 || existing != nil {
		t.Fatalf("migração: %d %v %v", school, existing, err)
	}
	if err = migrateCourses(db); err != nil {
		t.Fatalf("segunda execução: %v", err)
	}
}
