package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Exercita o cadastro e o planejamento reais em um banco temporário, sem SMTP.
func TestPlanejamentoMultiplosDiasETipos(t *testing.T) {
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
	post("/filhos?novo", url.Values{"nome": {"Aluno fictício"}})
	post("/escolas?novo", url.Values{"nome": {"Escola fictícia"}, "estado": {"Ativa"}})
	post("/anos?novo", url.Values{"ano": {"2027"}, "estado": {"Planejado"}, "inicio": {"2027-01-01"}, "fim": {"2027-12-31"}})
	post("/matriculas?novo", url.Values{"filho": {"1"}, "escola": {"1"}, "letivo": {"1"}, "nivel": {"5"}, "turma": {"Teste"}, "estado": {"Ativa"}, "inicio": {"2027-01-01"}})
	for _, name := range []string{"Matemática", "Português", "Ciências"} {
		post("/materias?novo", url.Values{"matricula": {"1"}, "nome": {name}})
	}
	post("/aulas?novo", url.Values{"materia": {"1"}, "dia": {"Quarta-feira"}, "inicio": {"09:00"}, "fim": {"10:00"}})
	for _, day := range []string{"2027-03-08", "2027-03-09", "2027-03-10"} {
		post("/dias?novo", url.Values{"matricula": {"1"}, "data": {day}, "frequencia": {"Presente"}, "motivo": {"Não se aplica"}})
	}
	items := []struct{ day, subject, kind, title, due string }{
		{"1", "1", "Lição de casa", "Dever", ""},
		{"1", "2", "Entrega de trabalho", "Trabalho", "2027-03-15"},
		{"2", "3", "Prova ou avaliação", "Prova", "2027-03-12"},
		{"3", "2", "Estudo ou revisão", "Revisão", "2027-03-12"},
		{"3", "3", "Apresentação", "Apresentação", "2027-03-16"},
		{"2", "", "Recado", "Recado individual", "2027-03-10"},
	}
	for _, x := range items {
		post("/agenda?novo", url.Values{"dia_id": {x.day}, "materia": {x.subject}, "tipo": {x.kind}, "titulo": {x.title}, "data": {x.due}, "estado": {"Pendente"}})
	}
	for _, day := range []struct{ weekday, total, other string }{{"1", "120", "30"}, {"2", "120", "60"}, {"3", "60", "0"}, {"4", "60", "0"}, {"5", "60", "0"}} {
		post("/planejamento?filho=1", url.Values{"acao": {"rotina"}, "semana": {day.weekday}, "minutos": {day.total}, "outras": {day.other}})
	}
	for _, x := range []struct{ id, minutes string }{{"1", "60"}, {"2", "240"}, {"3", "90"}, {"4", "60"}, {"5", "60"}} {
		post("/planejamento?filho=1", url.Values{"acao": {"tarefa"}, "tarefa": {x.id}, "minutos": {x.minutes}, "antecedencia": {"2"}})
	}
	now := time.Date(2027, 3, 8, 8, 0, 0, 0, time.UTC)
	load := func() planningPage {
		t.Helper()
		p := planningPage{Child: "1"}
		if e := a.loadPlanning(&p, now); e != nil {
			t.Fatal(e)
		}
		return p
	}
	byTitle := func(p planningPage) map[string]planTask {
		m := map[string]planTask{}
		for _, x := range p.Tasks {
			m[x.Title] = x
		}
		return m
	}
	checkSlots := func(p planningPage) {
		t.Helper()
		for _, s := range p.Slots {
			if s.Used+s.Other+s.Done > s.Capacity {
				t.Fatalf("capacidade excedida: %+v", s)
			}
			for _, entry := range s.Entries {
				if s.Date >= entry.Deadline {
					t.Fatalf("tarefa no dia de entrega ou depois: %+v %+v", s, entry)
				}
				if entry.ID == "3" && s.Date < "2027-03-09" || (entry.ID == "4" || entry.ID == "5") && s.Date < "2027-03-10" {
					t.Fatalf("tarefa antes do dia de cadastro: %+v", entry)
				}
			}
		}
	}
	p := load()
	checkSlots(p)
	tasks := byTitle(p)
	if len(tasks) != 5 || tasks["Dever"].Deadline != "2027-03-10" {
		t.Fatalf("tipos ou prazo automático: %+v", tasks)
	}
	if tasks["Trabalho"].Remaining != 120 || tasks["Trabalho"].Warning == "" {
		t.Fatalf("falta de tempo não detectada: %+v", tasks["Trabalho"])
	}
	for _, name := range []string{"Dever", "Prova", "Revisão", "Apresentação"} {
		if tasks[name].Remaining != 0 {
			t.Fatalf("%s deveria caber: %+v", name, tasks[name])
		}
	}
	for _, s := range p.Slots {
		if s.Date == "2027-03-13" || s.Date == "2027-03-14" {
			t.Fatalf("fim de semana não configurado: %+v", s)
		}
	}
	post("/planejamento?filho=1", url.Values{"acao": {"excecao"}, "data": {"2027-03-13"}, "minutos": {"120"}, "outras": {"0"}})
	p = load()
	checkSlots(p)
	tasks = byTitle(p)
	if tasks["Trabalho"].Remaining != 0 {
		t.Fatalf("sábado extra não acomodou o trabalho: %+v", tasks["Trabalho"])
	}
	saturday := false
	for _, s := range p.Slots {
		if s.Date == "2027-03-13" && s.Used == 120 {
			saturday = true
		}
	}
	if !saturday {
		t.Fatalf("sábado extra não utilizado: %+v", p.Slots)
	}
	// O relógio do cenário é simulado; a tela rejeita progresso futuro no relógio real.
	if _, err = a.db.Exec(`INSERT INTO estudo_progresso(agenda,data,minutos) VALUES(1,'2027-03-08',30)`); err != nil {
		t.Fatal(err)
	}
	p = load()
	checkSlots(p)
	tasks = byTitle(p)
	if tasks["Dever"].Done != 30 || tasks["Dever"].Remaining != 0 || len(p.Slots) == 0 || p.Slots[0].Done != 30 {
		t.Fatalf("progresso não considerado: %+v %+v", tasks["Dever"], p.Slots)
	}
	post("/planejamento?filho=1", url.Values{"acao": {"concluir"}, "tarefa": {"1"}})
	p = load()
	checkSlots(p)
	if _, ok := byTitle(p)["Dever"]; ok {
		t.Fatal("tarefa concluída continua no plano")
	}
}
