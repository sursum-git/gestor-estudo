package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProximaAulaComExtra(t *testing.T) {
	start := time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
	date, ok := nextLessonDate(start, []time.Weekday{time.Monday}, []time.Time{start.AddDate(0, 0, 1)})
	if !ok || date.Format(time.DateOnly) != "2027-03-06" {
		t.Fatalf("aula extraordinária: %v %v", date, ok)
	}
	date, ok = nextLessonDate(start, []time.Weekday{time.Friday}, nil)
	if !ok || date.Format(time.DateOnly) != "2027-03-12" {
		t.Fatalf("próxima semana: %v %v", date, ok)
	}
}
func TestPlanejamentoDividePrazoLimiteEProgresso(t *testing.T) {
	today := time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
	tasks := []planTask{{ID: "1", Title: "Trabalho", SchoolDay: "2027-03-05", Deadline: "2027-03-09", Minutes: 180, Done: 30}, {ID: "2", Title: "Dever", SchoolDay: "2027-03-05", Deadline: "2027-03-08", Minutes: 60}}
	planned, slots := allocateStudy(today, tasks, func(d time.Time) studyDay {
		switch d.Weekday() {
		case time.Friday:
			return studyDay{Total: 120, Other: 60}
		case time.Saturday:
			return studyDay{Total: 60}
		case time.Monday:
			return studyDay{Total: 60}
		default:
			return studyDay{}
		}
	})
	if len(slots) != 3 || slots[0].Entries[0].Title != "Dever" || slots[1].Date != "2027-03-06" {
		t.Fatalf("distribuição inesperada: %+v", slots)
	}
	if planned[0].Remaining != 0 || planned[1].Remaining != 30 || planned[1].Warning == "" {
		t.Fatalf("sobrecarga não detectada: %+v", planned)
	}
	for _, s := range slots {
		if s.Used+s.Other > s.Capacity {
			t.Fatalf("excedeu capacidade: %+v", s)
		}
		if s.Date == "2027-03-07" {
			t.Fatal("domingo sem capacidade não deve ser usado")
		}
	}
}
func TestPlanejamentoProtegeFilhoECalculaPrazo(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'); INSERT INTO escolas(nome) VALUES('A'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'),(2,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'); INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Segunda-feira','',''); INSERT INTO dias(matricula,data) VALUES(1,'2027-03-05'); INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Exercícios','','','','Pendente'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('ana','Responsável','s',x'00',1),('beto','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["ana"] = session{User: identity{ID: 1, Version: 1, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	call := func(path string, values url.Values) *httptest.ResponseRecorder {
		method := "GET"
		body := ""
		if values != nil {
			method = "POST"
			body = values.Encode()
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "sessao", Value: "ana"})
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w
	}
	if w := call("/planejamento?filho=2", nil); w.Code != 404 {
		t.Fatalf("filho de outra família: %d", w.Code)
	}
	if w := call("/planejamento?filho=1", url.Values{"acao": {"tarefa"}, "tarefa": {"1"}, "minutos": {"90"}, "antecedencia": {"2"}}); w.Code != 303 {
		t.Fatalf("configuração: %d %s", w.Code, w.Body.String())
	}
	v := planningPage{Child: "1"}
	if err = a.loadPlanning(&v, time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if len(v.Tasks) != 1 || v.Tasks[0].Deadline != "2027-03-08" {
		t.Fatalf("prazo da aula: %+v", v.Tasks)
	}
	if w := call("/planejamento?filho=1", url.Values{"acao": {"excecao"}, "data": {"2027-03-06"}, "minutos": {"90"}, "outras": {"120"}}); w.Code != 400 {
		t.Fatalf("outras acima do total: %d", w.Code)
	}
	if _, err = a.db.Exec("DELETE FROM estudo_tarefas WHERE agenda=1"); err != nil {
		t.Fatal(err)
	}
	v = planningPage{Child: "1"}
	if err = a.loadPlanning(&v, time.Date(2027, 3, 7, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if len(v.Reminders) != 1 {
		t.Fatalf("prazo deve gerar aviso mesmo sem estimativa: %+v", v.Reminders)
	}
	if w := call("/planejamento?filho=1", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Marcar tarefa como concluída") {
		t.Fatalf("conclusão sem estimativa deve estar disponível: %d %s", w.Code, w.Body.String())
	}

}
func TestAvisoLidoNaoEnviaEmailEAvisoNaoLidoEnviaUmaVez(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'); INSERT INTO escolas(nome) VALUES('A'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-03-05'); INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Exercícios','','2027-03-08','','Pendente'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('ana','Responsável','s',x'00',1),('beto','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2); INSERT INTO estudo_tarefas(agenda,minutos,antecedencia) VALUES(1,60,2); INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(1,'ana@example.com',60);`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 3, 6, 12, 0, 0, 0, time.UTC)
	if err = a.createStudyAlerts(now); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(now); err != nil {
		t.Fatal(err)
	}
	var id, count int
	if err = a.db.QueryRow("SELECT count(*),min(id) FROM estudo_avisos WHERE usuario=1").Scan(&count, &id); err != nil || count != 1 {
		t.Fatalf("avisos duplicados: %d %v", count, err)
	}
	if _, err = a.db.Exec("UPDATE estudo_tarefas SET prazo_manual='2027-03-20' WHERE agenda=1"); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(now); err != nil {
		t.Fatal(err)
	}
	var active int
	if err = a.db.QueryRow("SELECT ativo FROM estudo_avisos WHERE id=?", id).Scan(&active); err != nil || active != 0 {
		t.Fatalf("aviso antigo deveria ficar inativo: %d %v", active, err)
	}
	if _, err = a.db.Exec("UPDATE estudo_tarefas SET prazo_manual='' WHERE agenda=1"); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(now); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow("SELECT ativo FROM estudo_avisos WHERE id=?", id).Scan(&active); err != nil || active != 1 {
		t.Fatalf("aviso voltou a ser relevante: %d %v", active, err)
	}

	a.sessions["beto"] = session{User: identity{ID: 2, Version: 1, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	a.sessions["ana"] = session{User: identity{ID: 1, Version: 1, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	read := func(user string) int {
		req := httptest.NewRequest("POST", "/avisos-estudo", strings.NewReader(url.Values{"id": {strconv.Itoa(id)}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "sessao", Value: user})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		return w.Code
	}
	if code := read("beto"); code != 404 {
		t.Fatalf("outra família marcou aviso: %d", code)
	}
	sent := 0
	send := func(to string, content studyMailContent) error {
		if to != "ana@example.com" {
			t.Fatalf("destinatário: %s", to)
		}
		if content.Child != "Ana" || !strings.Contains(content.Text, "Exercícios") || !strings.Contains(content.Text, "08/03/2027") || content.Overdue {
			t.Fatalf("conteúdo do lembrete: %+v", content)
		}
		sent++
		return nil
	}
	if err = a.pendingStudyMail(now.Add(59*time.Minute), send); err != nil || sent != 0 {
		t.Fatalf("enviado antes do prazo: %d %v", sent, err)
	}
	if code := read("ana"); code != 204 {
		t.Fatalf("confirmar leitura: %d", code)
	}
	if err = a.pendingStudyMail(now.Add(2*time.Hour), send); err != nil || sent != 0 {
		t.Fatalf("aviso lido enviado: %d %v", sent, err)
	}
	if _, err = a.db.Exec("UPDATE estudo_avisos SET lido_em='' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	failed := 0
	failSend := func(string, studyMailContent) error { failed++; return fmt.Errorf("indisponível") }
	if err = a.pendingStudyMail(now.Add(2*time.Hour), failSend); err != nil || failed != 1 {
		t.Fatalf("falha deveria ficar para nova tentativa: %d %v", failed, err)
	}
	if err = a.pendingStudyMail(now.Add(2*time.Hour+10*time.Minute), send); err != nil || sent != 0 {
		t.Fatalf("tentou cedo demais: %d %v", sent, err)
	}
	if err = a.pendingStudyMail(now.Add(2*time.Hour+16*time.Minute), send); err != nil || sent != 1 {
		t.Fatalf("não enviou aviso pendente: %d %v", sent, err)
	}
	if err = a.pendingStudyMail(now.Add(3*time.Hour), send); err != nil || sent != 1 {
		t.Fatalf("enviou duplicado: %d %v", sent, err)
	}
}

func TestTempoJaRealizadoContaNoLimiteDoDia(t *testing.T) {
	today := time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
	tasks := []planTask{{ID: "1", Title: "Exercício", SchoolDay: "2027-03-05", Deadline: "2027-03-06", Minutes: 60, Done: 20}}
	planned, slots := allocateStudy(today, tasks, func(time.Time) studyDay { return studyDay{Total: 90, Other: 30, Done: 20} })
	if len(slots) != 1 || slots[0].Used != 40 || slots[0].Done != 20 || planned[0].Remaining != 0 {
		t.Fatalf("limite ou progresso incorreto: %+v %+v", planned, slots)
	}
}
func TestPrazosDeEmailPorTipoEPorResponsavel(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	now := time.Date(2027, 3, 6, 12, 0, 0, 0, time.UTC)
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'); INSERT INTO escolas(nome) VALUES('A'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-03-05'); INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Dever','','2027-03-08','','Pendente'),(1,1,'Entrega de trabalho','Trabalho','','2027-03-08','','Pendente'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','s',x'00',1),('mae','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,1); INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(1,'pai@example.com',60),(2,'mae@example.com',60); INSERT INTO estudo_config_tipo(usuario,tipo,atraso_min) VALUES(1,'Lição de casa',30),(1,'Entrega de trabalho',120),(2,'Lição de casa',90);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []int{1, 2} {
		for _, task := range []int{1, 2} {
			_, err = a.db.Exec(`INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(?,1,?,'prazo:2027-03-08','teste',?)`, user, task, now.Format(time.RFC3339))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	sent := map[string]int{}
	send := func(to string, content studyMailContent) error { sent[to]++; return nil }
	for _, step := range []struct{ minutes, pai, mae int }{{29, 0, 0}, {30, 1, 0}, {60, 1, 1}, {90, 1, 2}, {120, 2, 2}} {
		if err = a.pendingStudyMail(now.Add(time.Duration(step.minutes)*time.Minute), send); err != nil {
			t.Fatal(err)
		}
		if sent["pai@example.com"] != step.pai || sent["mae@example.com"] != step.mae {
			t.Fatalf("após %d minutos: %+v", step.minutes, sent)
		}
	}
}

func TestConfiguracaoPorTipoNaoAlteraOutroResponsavel(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','s',x'00',1),('mae','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,1); INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(1,'pai@example.com',1440),(2,'mae@example.com',1440);`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["pai"] = session{User: identity{ID: 1, Version: 1, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	call := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/planejamento?filho=1", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "sessao", Value: "pai"})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	if w := call(url.Values{"acao": {"atraso_tipo"}, "tipo": {"Lição de casa"}, "atraso": {"30"}, "usuario": {"2"}}); w.Code != 303 {
		t.Fatalf("salvar intervalo: %d %s", w.Code, w.Body.String())
	}
	var count, delay int
	if err = a.db.QueryRow(`SELECT COUNT(*),max(atraso_min) FROM estudo_config_tipo WHERE usuario=1 AND tipo='Lição de casa'`).Scan(&count, &delay); err != nil || count != 1 || delay != 30 {
		t.Fatalf("regra do pai: %d %d %v", count, delay, err)
	}
	if err = a.db.QueryRow(`SELECT COUNT(*) FROM estudo_config_tipo WHERE usuario=2`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("alterou outra conta: %d %v", count, err)
	}
	if w := call(url.Values{"acao": {"atraso_tipo"}, "tipo": {"Recado"}, "atraso": {"1"}}); w.Code != 400 {
		t.Fatalf("tipo não permitido: %d", w.Code)
	}
	if w := call(url.Values{"acao": {"padrao_tipo"}, "tipo": {"Lição de casa"}}); w.Code != 303 {
		t.Fatalf("voltar ao padrão: %d", w.Code)
	}
	if err = a.db.QueryRow(`SELECT COUNT(*) FROM estudo_config_tipo WHERE usuario=1`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("regra não removida: %d %v", count, err)
	}
}
func TestTarefaAtrasadaConsideraDataEHorario(t *testing.T) {
	loc := time.FixedZone("teste", -3*60*60)
	for _, tc := range []struct {
		data, hora, agora string
		atrasada          bool
	}{
		{"2027-03-08", "", "2027-03-08T23:59:00-03:00", false},
		{"2027-03-08", "", "2027-03-09T00:00:00-03:00", true},
		{"2027-03-08", "14:00", "2027-03-08T13:59:59-03:00", false},
		{"2027-03-08", "14:00", "2027-03-08T14:00:00-03:00", true},
		{"", "", "2027-03-09T00:00:00-03:00", false},
	} {
		now, e := time.Parse(time.RFC3339, tc.agora)
		if e != nil {
			t.Fatal(e)
		}
		now = now.In(loc)
		if got := studyTaskOverdue(tc.data, tc.hora, now); got != tc.atrasada {
			t.Fatalf("%+v: resultado %v", tc, got)
		}
	}
}

func TestAvisoAtrasoAposPrazoLidoEIsoladoPorResponsavel(t *testing.T) {
	t.Setenv("GESTOR_URL_PUBLICA", "https://estudos.example.com")
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'); INSERT INTO escolas(nome) VALUES('A'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'),(2,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-03-05'),(2,'2027-03-05'); INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Dever','','2027-03-08','','Pendente'),(2,2,'Lição de casa','Outro aluno','','2027-03-08','','Concluído'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','s',x'00',1),('mae','Responsável','s',x'00',1),('outro','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,1),(3,2); INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(1,'pai@example.com',60),(2,'mae@example.com',60);`)
	if err != nil {
		t.Fatal(err)
	}
	before := time.Date(2027, 3, 8, 12, 0, 0, 0, time.UTC)
	if err = a.createStudyAlerts(before); err != nil {
		t.Fatal(err)
	}
	var id int
	if err = a.db.QueryRow(`SELECT id FROM estudo_avisos WHERE usuario=1 AND agenda=1 AND evento='prazo:2027-03-08'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec(`UPDATE estudo_avisos SET lido_em=? WHERE id=?`, before.Format(time.RFC3339), id); err != nil {
		t.Fatal(err)
	}
	overdue := before.Add(24 * time.Hour)
	if err = a.createStudyAlerts(overdue); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(overdue); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario IN (1,2) AND agenda=1 AND evento='atraso:2027-03-08:' AND ativo=1 AND lido_em=''`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("avisos de atraso por pessoa: %d %v", count, err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario=3`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tarefa concluída ou vazamento: %d %v", count, err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario=2 AND evento='prazo:2027-03-08' AND ativo=1`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("lembrete antigo ainda ativo: %d %v", count, err)
	}
	sent := map[string]int{}
	send := func(to string, content studyMailContent) error {
		if !content.Overdue {
			t.Fatal("e-mail de atraso não identificado")
		}
		if content.Link != "https://estudos.example.com/tarefa?id=1" {
			t.Fatalf("link da tarefa inesperado: %q", content.Link)
		}
		if content.Child != "Ana" || !strings.Contains(content.Text, "Tarefa atrasada: Dever") || !strings.Contains(content.Text, "08/03/2027") {
			t.Fatalf("detalhes do e-mail: %+v", content)
		}

		sent[to]++
		return nil
	}
	if err = a.pendingStudyMail(overdue.Add(59*time.Minute), send); err != nil || len(sent) != 0 {
		t.Fatalf("enviado cedo: %v %v", sent, err)
	}
	if err = a.pendingStudyMail(overdue.Add(time.Hour), send); err != nil || sent["pai@example.com"] != 1 || sent["mae@example.com"] != 1 {
		t.Fatalf("envio atrasado: %v %v", sent, err)
	}
	if err = a.pendingStudyMail(overdue.Add(2*time.Hour), send); err != nil || sent["pai@example.com"] != 1 || sent["mae@example.com"] != 1 {
		t.Fatalf("envio duplicado: %v %v", sent, err)
	}
	if _, err = a.db.Exec(`UPDATE estudo_avisos SET lido_em=? WHERE usuario=1 AND evento='atraso:2027-03-08:'`, overdue.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(overdue.Add(24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario=1 AND evento LIKE 'atraso:%' AND lido_em=''`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("aviso lido recriado: %d %v", count, err)
	}
	v := planningPage{Child: "1"}
	if err = a.loadPlanning(&v, overdue.Add(24*time.Hour)); err != nil || len(v.Overdue) != 1 {
		t.Fatalf("tarefa atrasada deve continuar visível: %+v %v", v.Overdue, err)
	}
	if !strings.Contains(v.Overdue[0].Warning, "Prazo vencido") {
		t.Fatalf("orientação de tarefa atrasada: %+v", v.Overdue[0])
	}

	if _, err = a.db.Exec(`UPDATE agenda SET data='2027-03-12' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err = a.createStudyAlerts(overdue.Add(24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario=2 AND evento LIKE 'atraso:%' AND ativo=1 AND lido_em=''`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("aviso antigo não cancelado: %d %v", count, err)
	}
}
func TestProximaAulaNoEmailConsideraHorarioEExcecao(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'); INSERT INTO escolas(nome) VALUES('A'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(1,'História'); INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Sexta-feira','10:00','11:00'),(1,'Segunda-feira','09:00','10:00'),(2,'Segunda-feira','',''); INSERT INTO estudo_aulas_extra(materia,data) VALUES(1,'2027-03-06');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   int
		date string
		want []string
	}{{1, "2027-03-05T08:00:00Z", []string{"05/03/2027", "10:00", "11:00"}}, {1, "2027-03-05T12:00:00Z", []string{"06/03/2027", "aula extra", "horário não informado"}}, {1, "2027-03-06T12:00:00Z", []string{"06/03/2027", "confirme se ainda ocorrerá hoje"}}, {1, "2027-03-07T12:00:00Z", []string{"08/03/2027", "09:00"}}, {2, "2027-03-08T12:00:00Z", []string{"08/03/2027", "horário não informado"}}} {
		now, e := time.Parse(time.RFC3339, tc.date)
		if e != nil {
			t.Fatal(e)
		}
		got, e := a.nextLessonForMail(tc.id, now)
		if e != nil {
			t.Fatal(e)
		}
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Fatalf("%s: %q não contém %q", tc.date, got, want)
			}
		}
	}
	got, err := a.nextLessonForMail(999, time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC))
	if err != nil || got != "" {
		t.Fatalf("sem grade: %q %v", got, err)
	}
	if _, err = a.db.Exec(`UPDATE anos SET inicio='2027-03-01',fim='2027-03-05' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	got, err = a.nextLessonForMail(1, time.Date(2027, 3, 5, 12, 0, 0, 0, time.UTC))
	if err != nil || got != "" {
		t.Fatalf("aula não deve ultrapassar fim do ano: %q %v", got, err)
	}
	if _, err = a.db.Exec(`UPDATE anos SET inicio='2027-03-09',fim='2027-04-30' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	got, err = a.nextLessonForMail(1, time.Date(2027, 3, 5, 8, 0, 0, 0, time.UTC))
	if err != nil || !strings.Contains(got, "12/03/2027") {
		t.Fatalf("aula antes do início do ano: %q %v", got, err)
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET fim='2027-03-11' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	got, err = a.nextLessonForMail(1, time.Date(2027, 3, 9, 8, 0, 0, 0, time.UTC))
	if err != nil || got != "" {
		t.Fatalf("aula não deve ultrapassar fim da matrícula: %q %v", got, err)
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET fim='' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec(`UPDATE matriculas SET estado='Concluída' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	got, err = a.nextLessonForMail(1, time.Date(2027, 3, 5, 8, 0, 0, 0, time.UTC))
	if err != nil || got != "" {
		t.Fatalf("matrícula concluída não deve ter próxima aula: %q %v", got, err)
	}
	lesson, ok, err := a.findNextLesson(1, time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC), true)
	if err != nil || !ok || lesson.date.Format(time.DateOnly) != "2027-03-12" {
		t.Fatalf("prazo histórico de dever deve continuar consultável: %+v %v %v", lesson, ok, err)
	}

}
