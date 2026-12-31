package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Dados fictícios: todas as requisições usam a aplicação e um SQLite temporário.
func TestCenarioCompletoCadastroEPlanejamento(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.sessions["admin"] = session{User: identity{ID: 0, Role: "Administrador"}, Expires: time.Now().Add(time.Hour)}
	post := func(path string, values url.Values) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "sessao", Value: "admin"})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != http.StatusSeeOther {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	post("/filhos?novo", url.Values{"nome": {"Criança fictícia"}})
	post("/escolas?novo", url.Values{"nome": {"Escola fictícia"}, "estado": {"Ativa"}})
	post("/anos?novo", url.Values{"ano": {"2020"}, "estado": {"Planejado"}, "inicio": {"2020-01-01"}, "fim": {"2020-12-31"}})
	post("/matriculas?novo", url.Values{"filho": {"1"}, "escola": {"1"}, "letivo": {"1"}, "nivel": {"5"}, "turma": {"A"}, "estado": {"Ativa"}, "inicio": {"2020-01-01"}})
	for _, name := range []string{"Matemática", "Português", "Ciências"} {
		post("/materias?novo", url.Values{"matricula": {"1"}, "nome": {name}})
	}
	for _, lesson := range []struct{ id, day, start, end string }{{"1", "Segunda-feira", "09:00", "10:00"}, {"2", "Terça-feira", "10:00", "11:00"}, {"3", "Quarta-feira", "11:00", "12:00"}} {
		post("/aulas?novo", url.Values{"materia": {lesson.id}, "dia": {lesson.day}, "inicio": {lesson.start}, "fim": {lesson.end}})
	}
	post("/dias?novo", url.Values{"matricula": {"1"}, "data": {"2020-03-06"}, "frequencia": {"Presente"}, "motivo": {"Não se aplica"}})
	for _, item := range []struct{ kind, title, subject, due string }{{"Lição de casa", "Dever de matemática", "1", ""}, {"Entrega de trabalho", "Trabalho de português", "2", "2020-03-10"}, {"Prova ou avaliação", "Prova de ciências", "3", "2020-03-11"}, {"Lição de casa", "Sem matéria e sem prazo", "", ""}, {"Recado", "Recado individual", "", ""}} {
		post("/agenda?novo", url.Values{"dia_id": {"1"}, "materia": {item.subject}, "tipo": {item.kind}, "titulo": {item.title}, "data": {item.due}, "estado": {"Pendente"}})
	}
	for _, d := range []string{"1", "2", "5"} {
		post("/planejamento?filho=1", url.Values{"acao": {"rotina"}, "semana": {d}, "minutos": {"120"}, "outras": {"60"}})
	}
	post("/planejamento?filho=1", url.Values{"acao": {"excecao"}, "data": {"2020-03-07"}, "minutos": {"90"}, "outras": {"0"}})
	for _, task := range []struct{ id, minutes string }{{"1", "90"}, {"2", "150"}, {"3", "60"}} {
		post("/planejamento?filho=1", url.Values{"acao": {"tarefa"}, "tarefa": {task.id}, "minutos": {task.minutes}, "antecedencia": {"2"}})
	}
	now := time.Date(2020, 3, 6, 8, 0, 0, 0, time.UTC)
	p := planningPage{Child: "1"}
	if err = a.loadPlanning(&p, now); err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]planTask{}
	for _, task := range p.Tasks {
		byTitle[task.Title] = task
	}
	if len(p.Tasks) != 4 || byTitle["Dever de matemática"].Deadline != "2020-03-09" || byTitle["Sem matéria e sem prazo"].Deadline != "" {
		t.Fatalf("prazos ou tipos: %+v", p.Tasks)
	}
	if _, err = a.db.Exec(`UPDATE anos SET fim='2020-03-06' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	bounded := planningPage{Child: "1"}
	if err = a.loadPlanning(&bounded, now); err != nil {
		t.Fatal(err)
	}
	for _, task := range bounded.Tasks {
		if task.ID == "1" && task.Deadline != "" {
			t.Fatalf("dever não deve vencer fora do ano letivo: %+v", task)
		}
	}
	if _, err = a.db.Exec(`UPDATE anos SET fim='2020-12-31' WHERE id=1`); err != nil {
		t.Fatal(err)
	}

	if byTitle["Trabalho de português"].Remaining != 30 || !strings.Contains(byTitle["Trabalho de português"].Warning, "30 min") {
		t.Fatalf("deve detectar falta de tempo: %+v", byTitle["Trabalho de português"])
	}
	for _, slot := range p.Slots {
		if slot.Used+slot.Other+slot.Done > slot.Capacity {
			t.Fatalf("limite ultrapassado: %+v", slot)
		}
		if slot.Date == "2020-03-08" {
			t.Fatal("domingo não configurado foi usado")
		}
	}
	post("/planejamento?filho=1", url.Values{"acao": {"excecao"}, "data": {"2020-03-07"}, "minutos": {"120"}, "outras": {"0"}})
	p = planningPage{Child: "1"}
	if err = a.loadPlanning(&p, now); err != nil {
		t.Fatal(err)
	}
	for _, task := range p.Tasks {
		if task.Title == "Trabalho de português" && task.Remaining != 0 {
			t.Fatalf("sábado deveria acomodar trabalho: %+v", task)
		}
	}
	post("/planejamento?filho=1", url.Values{"acao": {"progresso"}, "tarefa": {"1"}, "data": {"2020-03-06"}, "minutos": {"30"}})
	p = planningPage{Child: "1"}
	if err = a.loadPlanning(&p, now); err != nil {
		t.Fatal(err)
	}
	if len(p.Slots) == 0 || p.Slots[0].Done != 30 || p.Slots[0].Used+p.Slots[0].Other+p.Slots[0].Done > p.Slots[0].Capacity {
		t.Fatalf("progresso ou limite: %+v", p.Slots)
	}
	post("/planejamento?filho=1", url.Values{"acao": {"aula_extra"}, "materia": {"1"}, "data": {"2020-03-07"}})
	lesson, err := a.nextLessonForMail(1, now)
	if err != nil || !strings.Contains(lesson, "07/03/2020") || !strings.Contains(lesson, "aula extra") {
		t.Fatalf("aula extra: %q %v", lesson, err)
	}
	p = planningPage{Child: "1"}
	if err = a.loadPlanning(&p, now); err != nil {
		t.Fatal(err)
	}
	for _, task := range p.Tasks {
		if task.ID == "1" && task.Deadline != "2020-03-07" {
			t.Fatalf("dever deve vencer na aula extra: %+v", task)
		}
	}
	_, err = a.db.Exec(`INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(0,'teste@example.com',1); INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(0,1,1,'teste:completo','Dever de matemática','2020-03-01T00:00:00Z');`)
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	if err = a.pendingStudyMail(now, func(to string, content studyMailContent) error {
		if to != "teste@example.com" || content.Subject != "Matemática" || !strings.Contains(content.NextLesson, "07/03/2020") || !strings.Contains(content.Text, "Dever de matemática") {
			t.Fatalf("conteúdo do e-mail: %s %+v", to, content)
		}
		sent++
		return nil
	}); err != nil || sent != 1 {
		t.Fatalf("envio simulado: %d %v", sent, err)
	}
	post("/planejamento?filho=1", url.Values{"acao": {"concluir"}, "tarefa": {"1"}})
	p = planningPage{Child: "1"}
	if err = a.loadPlanning(&p, now); err != nil {
		t.Fatal(err)
	}
	for _, task := range p.Tasks {
		if task.ID == "1" {
			t.Fatal("tarefa concluída continua no plano")
		}
	}
}
