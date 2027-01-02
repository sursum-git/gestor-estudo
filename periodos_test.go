package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPeriodosAPIEDisciplinas(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027');
INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'),(2,1,1,'4','A','2027-01-01','Ativa');
INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(1,'Português'),(2,'Ciências');
INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);
INSERT INTO estudo_bimestres(matricula,nome,inicio,fim) VALUES(1,'Antigo','2027-01-01','2027-02-28');
INSERT INTO estudo_materias(disciplina,nome,situacao) VALUES(1,'Frações','Pendente'),(2,'Leitura','Pendente');`)
	if err != nil {
		t.Fatal(err)
	}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	periodToken, err := a.createScopedIntegrationToken(ana, "teste", "periodos")
	if err != nil {
		t.Fatal(err)
	}
	agendaToken, err := a.createIntegrationToken(ana, "agenda")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/api/periodos?crianca_id=1", "", agendaToken); w.Code != 403 {
		t.Fatalf("escopo antigo: %d", w.Code)
	}
	if w := call("GET", "/api/agenda", "", periodToken); w.Code != 403 {
		t.Fatalf("escopo de período: %d", w.Code)
	}
	if w := call("GET", "/api/periodos/contexto", "", periodToken); w.Code != 200 || strings.Contains(w.Body.String(), "Bruno") {
		t.Fatalf("contexto: %d %s", w.Code, w.Body.String())
	}
	if w := call("GET", "/api/periodos?crianca_id=2", "", periodToken); w.Code != 404 {
		t.Fatalf("outra família: %d", w.Code)
	}
	body := `{"crianca_id":1,"matricula_id":1,"nome":"Avaliação","inicio":"2027-02-01","fim":"2027-04-30","disciplina_ids":[1,2]}`
	if w := call("POST", "/api/periodos", body, periodToken); w.Code != 201 {
		t.Fatalf("criação: %d %s", w.Code, w.Body.String())
	}
	if w := call("GET", "/api/periodos?crianca_id=1", "", periodToken); w.Code != 200 || !strings.Contains(w.Body.String(), `"disciplina_ids":[1,2]`) || !strings.Contains(w.Body.String(), "Antigo") {
		t.Fatalf("consulta: %d %s", w.Code, w.Body.String())
	}
	invalid := `{"id":2,"crianca_id":1,"matricula_id":1,"nome":"Inválido","inicio":"2027-02-01","fim":"2027-04-30","disciplina_ids":[3]}`
	if w := call("POST", "/api/periodos", invalid, periodToken); w.Code != 400 {
		t.Fatalf("disciplina alheia: %d %s", w.Code, w.Body.String())
	}
	var name string
	var count int
	if err = a.db.QueryRow(`SELECT nome,(SELECT count(*) FROM estudo_periodo_disciplinas WHERE periodo=2) FROM estudo_bimestres WHERE id=2`).Scan(&name, &count); err != nil || name != "Avaliação" || count != 2 {
		t.Fatalf("alteração inválida não foi revertida: %q %d %v", name, count, err)
	}
	if _, err = a.savePeriod(ana, periodCommand{ID: 2, ChildID: 1, EnrollmentID: 1, Name: "Avaliação", Start: "2027-02-01", End: "2027-04-30", DisciplineIDs: []int64{1}, ReplaceDisciplines: true}); err != nil {
		t.Fatal(err)
	}
	v, err := a.loadStudyOverview(ana, "1", "2", time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || v.Remaining != 1 || len(v.PeriodViews) != 2 {
		t.Fatalf("painel: %+v %v", v, err)
	}
	v, err = a.loadStudyOverview(ana, "1", "1", time.Now())
	if err != nil || v.Remaining != 2 {
		t.Fatalf("bimestre antigo: %+v %v", v, err)
	}
}
