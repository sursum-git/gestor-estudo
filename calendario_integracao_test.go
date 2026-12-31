package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func calendarFixture(t *testing.T) *app {
	t.Helper()
	a, e := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.db.Close() })
	_, e = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'),('Carla'); INSERT INTO escolas(nome) VALUES('A'),('B'); INSERT INTO anos(ano,inicio,fim) VALUES('2027','2027-01-01','2027-12-31');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'),(2,1,1,'4','A','2027-01-01','Ativa'),(3,2,1,'4','A','2027-01-01','Ativa');
 INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Matemática'),(3,'Matemática'); INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Segunda-feira','09:00','10:00');
 INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'),('carla','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3);`)
	if e != nil {
		t.Fatal(e)
	}
	for i, name := range []string{"ana", "bruno", "carla"} {
		a.sessions[name] = session{User: identity{ID: i + 1, Version: 1, Name: name, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	}
	h := sha256.Sum256([]byte("token-ficticio"))
	if _, e = a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash) VALUES(1,1,'teste',?)`, h[:]); e != nil {
		t.Fatal(e)
	}
	return a
}
func TestCalendarioEscolaEMatricula(t *testing.T) {
	a := calendarFixture(t)
	admin := identity{Role: "Administrador"}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	if e := a.saveCalendar(admin, calendarCommand{Scope: "escola", Target: "1", Date: "2027-02-01", Kind: "Não letivo", Description: "Feriado"}); e != nil {
		t.Fatal(e)
	}
	if e := a.saveCalendar(admin, calendarCommand{Scope: "escola", Target: "2", Date: "2027-02-02", Kind: "Não letivo", Description: "Escola B privada"}); e != nil {
		t.Fatal(e)
	}
	if e := a.saveCalendar(ana, calendarCommand{Scope: "escola", Target: "1", Date: "2027-02-08", Kind: "Não letivo"}); e == nil {
		t.Fatal("responsável alterou calendário da escola")
	}
	if e := a.saveCalendar(ana, calendarCommand{Scope: "matricula", Target: "2", Date: "2027-02-01", Kind: "Letivo"}); e == nil {
		t.Fatal("responsável alterou matrícula alheia")
	}
	if e := a.saveCalendar(ana, calendarCommand{Scope: "matricula", Target: "1", Date: "2027-02-01", Kind: "Letivo"}); e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		id   int
		want string
	}{{1, "Letivo"}, {2, "Não letivo"}, {3, ""}} {
		got, e := calendarStatusDB(a.db, x.id, "2027-02-01")
		if e != nil || got != x.want {
			t.Fatalf("matrícula %d: %q %v", x.id, got, e)
		}
	}
	if e := a.saveCalendar(ana, calendarCommand{Scope: "matricula", Target: "1", Date: "2027-02-01", Remove: true}); e != nil {
		t.Fatal(e)
	}
	got, e := calendarStatusDB(a.db, 1, "2027-02-01")
	if e != nil || got != "Não letivo" {
		t.Fatal("remoção não retomou regra da escola")
	}
	lesson, ok, e := a.findNextLesson(1, time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC), true)
	if e != nil || !ok || lesson.date.Format(time.DateOnly) != "2027-02-08" {
		t.Fatalf("aula em feriado: %#v %v %v", lesson, ok, e)
	}
	if e = a.saveCalendar(ana, calendarCommand{Scope: "matricula", Target: "1", Date: "2027-02-01", Kind: "Letivo"}); e != nil {
		t.Fatal(e)
	}
	lesson, ok, e = a.findNextLesson(1, time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC), true)
	if e != nil || !ok || lesson.date.Format(time.DateOnly) != "2027-02-01" {
		t.Fatal("exceção da matrícula não prevaleceu")
	}
	if e = a.saveCalendar(bruno, calendarCommand{Scope: "matricula", Target: "2", Date: "2027-02-30", Kind: "Letivo"}); e == nil {
		t.Fatal("data inválida aceita")
	}
	var days int
	if e = a.db.QueryRow(`SELECT count(*) FROM dias`).Scan(&days); e != nil || days != 0 {
		t.Fatal("calendário criou registro de presença")
	}
	req := httptest.NewRequest("GET", "/calendario", nil)
	req.AddCookie(&http.Cookie{Name: "sessao", Value: "ana"})
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Feriado") || strings.Contains(w.Body.String(), "Bruno") || strings.Contains(w.Body.String(), "Escola B privada") {
		t.Fatalf("visibilidade: %d %s", w.Code, w.Body.String())
	}
	a.sessions["admin"] = session{User: admin, Expires: time.Now().Add(time.Hour)}
	req = httptest.NewRequest("GET", "/calendario", nil)
	req.AddCookie(&http.Cookie{Name: "sessao", Value: "admin"})
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Escola B privada") || !strings.Contains(w.Body.String(), "Calendário geral da escola") {
		t.Fatalf("calendário administrativo: %d %s", w.Code, w.Body.String())
	}
	form := url.Values{"alcance": {"matricula"}, "alvo": {"1"}, "data": {"2027-02-06"}, "tipo": {"Letivo"}, "descricao": {"Sábado letivo"}, "acao": {"salvar"}}
	req = httptest.NewRequest("POST", "/calendario", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "sessao", Value: "ana"})
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("formulário: %d %s", w.Code, w.Body.String())
	}
	got, e = calendarStatusDB(a.db, 1, "2027-02-06")
	if e != nil || got != "Letivo" {
		t.Fatal("formulário não salvou sábado")
	}
}

func TestPropostaPorDataCriaDiaSomenteNaAprovacao(t *testing.T) {
	a := calendarFixture(t)
	call := func(method, path, body, token, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "sessao", Value: cookie})
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	ctx := call("GET", "/api/contexto", "", "token-ficticio", "")
	if ctx.Code != 200 || !strings.Contains(ctx.Body.String(), "Ana") || strings.Contains(ctx.Body.String(), "Bruno") {
		t.Fatalf("contexto sem dia: %d %s", ctx.Code, ctx.Body.String())
	}
	for _, body := range []string{`{"matricula_id":2,"data_registro":"2027-02-01","tipo":"Outro","titulo":"Intruso"}`, `{"matricula_id":1,"data_registro":"2027-02-01","disciplina_id":2,"tipo":"Outro","titulo":"Intruso"}`} {
		if w := call("POST", "/api/agenda", body, "token-ficticio", ""); w.Code != 404 {
			t.Fatalf("escopo alheio: %d", w.Code)
		}
	}
	if w := call("POST", "/api/agenda", `{"matricula_id":1,"data_registro":"2027-02-30","tipo":"Outro","titulo":"Inválida"}`, "token-ficticio", ""); w.Code != 400 {
		t.Fatalf("data inválida: %d", w.Code)
	}
	body := `{"matricula_id":1,"data_registro":"2027-02-01","disciplina_id":1,"tipo":"Lição de casa","titulo":"Frações","data":"2027-02-04"}`
	w := call("POST", "/api/agenda", body, "token-ficticio", "")
	if w.Code != 201 {
		t.Fatalf("proposta: %d %s", w.Code, w.Body.String())
	}
	var p struct {
		ID int `json:"id"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	var n int
	_ = a.db.QueryRow(`SELECT count(*) FROM dias`).Scan(&n)
	if n != 0 {
		t.Fatal("dia criado antes da revisão")
	}
	w = call("GET", "/integracoes", "", "", "ana")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "2027-02-01") || !strings.Contains(w.Body.String(), "Frações") {
		t.Fatalf("revisão: %d %s", w.Code, w.Body.String())
	}
	approve := url.Values{"acao": {"aprovar"}, "id": {"1"}}.Encode()
	call("POST", "/integracoes", approve, "", "bruno")
	_ = a.db.QueryRow(`SELECT count(*) FROM dias`).Scan(&n)
	if n != 0 {
		t.Fatal("outra família aprovou")
	}
	w = call("POST", "/integracoes", approve, "", "ana")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Item confirmado") {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	var frequency string
	if e := a.db.QueryRow(`SELECT frequencia FROM dias WHERE matricula=1 AND data='2027-02-01'`).Scan(&frequency); e != nil || frequency != "Não informada" {
		t.Fatalf("dia ou frequência: %q %v", frequency, e)
	}
	call("POST", "/integracoes", approve, "", "ana")
	_ = a.db.QueryRow(`SELECT count(*) FROM agenda WHERE titulo='Frações'`).Scan(&n)
	if n != 1 {
		t.Fatal("aprovação duplicou tarefa")
	}
	w = call("POST", "/api/agenda", body, "token-ficticio", "")
	if w.Code != 201 {
		t.Fatal("segunda proposta")
	}
	call("POST", "/integracoes", url.Values{"acao": {"aprovar"}, "id": {"2"}}.Encode(), "", "ana")
	_ = a.db.QueryRow(`SELECT count(*) FROM dias WHERE matricula=1 AND data='2027-02-01'`).Scan(&n)
	if n != 1 {
		t.Fatal("dia existente não foi reutilizado")
	}
	rejected := `{"matricula_id":1,"data_registro":"2027-03-01","tipo":"Outro","titulo":"Descartada"}`
	if w = call("POST", "/api/agenda", rejected, "token-ficticio", ""); w.Code != 201 {
		t.Fatal("proposta para descartar")
	}
	call("POST", "/integracoes", url.Values{"acao": {"rejeitar"}, "id": {"3"}}.Encode(), "", "ana")
	_ = a.db.QueryRow(`SELECT count(*) FROM dias WHERE matricula=1 AND data='2027-03-01'`).Scan(&n)
	if n != 0 {
		t.Fatal("rejeição criou dia")
	}
	revoked := `{"matricula_id":1,"data_registro":"2027-03-02","tipo":"Outro","titulo":"Acesso revogado"}`
	if w = call("POST", "/api/agenda", revoked, "token-ficticio", ""); w.Code != 201 {
		t.Fatal("proposta antes de revogar acesso")
	}
	if _, e := a.db.Exec(`DELETE FROM acessos WHERE usuario=1 AND filho=1`); e != nil {
		t.Fatal(e)
	}
	call("POST", "/integracoes", url.Values{"acao": {"aprovar"}, "id": {"4"}}.Encode(), "", "ana")
	_ = a.db.QueryRow(`SELECT count(*) FROM dias WHERE matricula=1 AND data='2027-03-02'`).Scan(&n)
	if n != 0 {
		t.Fatal("acesso revogado criou dia")
	}
}

func TestMigracaoPreservaPropostaAntiga(t *testing.T) {
	dbPath := t.TempDir() + "/db"
	a, e := openApp(dbPath, "senha-ficticia-12345")
	if e != nil {
		t.Fatal(e)
	}
	_, e = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'); INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00');
 DROP TABLE integracao_propostas;
 CREATE TABLE integracao_propostas(id INTEGER PRIMARY KEY,usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,dia INTEGER NOT NULL REFERENCES dias(id),dados TEXT NOT NULL,situacao TEXT NOT NULL DEFAULT 'Pendente',agenda INTEGER REFERENCES agenda(id),criado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO integracao_propostas(id,usuario,dia,dados,criado) VALUES(42,1,1,'{"dia_id":1,"tipo":"Outro","titulo":"Antiga","detalhes":"","data":"","hora":""}','2027-01-01 12:00:00');`)
	if e != nil {
		a.db.Close()
		t.Fatal(e)
	}
	if e = a.db.Close(); e != nil {
		t.Fatal(e)
	}
	a, e = openApp(dbPath, "senha-ficticia-12345")
	if e != nil {
		t.Fatal(e)
	}
	defer a.db.Close()
	var id, matricula int
	var data, criado string
	if e = a.db.QueryRow(`SELECT id,matricula,data_registro,criado FROM integracao_propostas WHERE id=42`).Scan(&id, &matricula, &data, &criado); e != nil || id != 42 || matricula != 1 || data != "2027-02-01" || criado != "2027-01-01 12:00:00" {
		t.Fatalf("migração: %d %d %q %q %v", id, matricula, data, criado, e)
	}
}
