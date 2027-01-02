package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAcompanhamentoPorFamiliaETurma(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'),('Carla'),('Dora'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027');
 INSERT INTO turmas(id,escola,letivo,nivel,nome) VALUES(1,1,1,'5','A'),(2,1,1,'5','B');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,turno,inicio,estado) VALUES(1,1,1,'5','A',1,'Manhã','2027-01-01','Ativa'),(2,1,1,'5','A',1,'Manhã','2027-01-01','Ativa'),(3,1,1,'5','A',1,'Tarde','2027-01-01','Ativa'),(4,1,1,'5','B',2,'Manhã','2027-01-01','Ativa');
 INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Matemática'),(3,'Matemática'),(4,'Matemática');
 INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Quarta-feira','09:00','10:00');
 INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'),(2,'2027-02-01');
 INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Dever de Ana','','2027-02-03','','Pendente'),(2,2,2,'Lição de casa','Dever de Bruno','','2027-02-03','','Pendente');
 INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Prazo automático','','','','Pendente');
 INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('ana','Responsável','s',x'00',1),('bruno','Responsável','s',x'00',1),('carla','Responsável','s',x'00',1),('dora','Responsável','s',x'00',1);
 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3),(4,4);`)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"ana", "bruno", "carla", "dora"} {
		a.sessions[name] = session{User: identity{ID: i + 1, Version: 1, Name: name, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	}
	call := func(user, path string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		method, body := "GET", ""
		if values != nil {
			method = "POST"
			body = values.Encode()
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "sessao", Value: user})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	post := func(user, child string, v url.Values, want int) {
		t.Helper()
		w := call(user, "/acompanhamento?filho="+child, v)
		if w.Code != want {
			t.Fatalf("%s %v: %d %s", user, v, w.Code, w.Body.String())
		}
	}
	post("ana", "1", url.Values{"acao": {"materia"}, "disciplina": {"1"}, "nome": {"Frações"}}, 303)
	post("ana", "1", url.Values{"acao": {"bimestre"}, "matricula": {"1"}, "nome": {"1º bimestre"}, "inicio": {"2027-02-01"}, "fim": {"2027-04-30"}}, 303)
	post("ana", "1", url.Values{"acao": {"bimestre"}, "id": {"1"}, "matricula": {"1"}, "nome": {"1º bimestre"}, "inicio": {"2027-02-01"}, "fim": {"2027-04-28"}}, 303)
	post("ana", "1", url.Values{"acao": {"situacao"}, "materia": {"1"}, "situacao": {"Revisar"}, "observacoes": {"Dificuldade privada"}}, 303)
	post("ana", "1", url.Values{"acao": {"vincular"}, "materia": {"1"}, "tarefa": {"2"}}, 400)
	post("ana", "1", url.Values{"acao": {"vincular"}, "materia": {"1"}, "tarefa": {"1"}}, 303)
	if _, err = a.db.Exec(`UPDATE agenda SET estado='Concluído' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	var current string
	var recorded int
	if err = a.db.QueryRow(`SELECT situacao FROM estudo_materias WHERE id=1`).Scan(&current); err != nil || current != "Revisar" {
		t.Fatalf("conclusão da tarefa não deve marcar matéria como aprendida: %q %v", current, err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_conclusoes WHERE tarefa=1`).Scan(&recorded); err != nil || recorded != 1 {
		t.Fatalf("histórico de conclusão: %d %v", recorded, err)
	}
	post("ana", "1", url.Values{"acao": {"referencia_bncc"}, "materia": {"1"}, "codigo": {"EF04MA09"}}, 303)
	post("ana", "1", url.Values{"acao": {"referencia_bncc"}, "materia": {"1"}, "codigo": {"EF04MA99"}}, 400)
	bncc := call("ana", "/bncc?filho=1&etapa=Ensino+Fundamental&ano=4&busca=EF04MA09", nil)
	if bncc.Code != 200 || !strings.Contains(bncc.Body.String(), "EF04MA09") || !strings.Contains(bncc.Body.String(), "Frações") {
		t.Fatalf("consulta da BNCC: %d %s", bncc.Code, bncc.Body.String())
	}
	if len(bnccItems) != 2829 {
		t.Fatalf("biblioteca incompleta: %d registros", len(bnccItems))
	}
	post("bruno", "2", url.Values{"acao": {"situacao"}, "materia": {"1"}, "situacao": {"Aprendida"}}, 404)
	post("ana", "1", url.Values{"acao": {"compartilhar"}, "materia": {"1"}}, 303)
	bruno := call("bruno", "/acompanhamento?filho=2", nil)
	if bruno.Code != 200 || !strings.Contains(bruno.Body.String(), "Frações") || strings.Contains(bruno.Body.String(), "Dificuldade privada") || strings.Contains(bruno.Body.String(), "Dever de Ana") {
		t.Fatalf("privacidade ou catálogo: %d %s", bruno.Code, bruno.Body.String())
	}
	carla := call("carla", "/acompanhamento?filho=3", nil)
	if strings.Contains(carla.Body.String(), "Frações") {
		t.Fatal("outro turno viu o catálogo")
	}
	dora := call("dora", "/acompanhamento?filho=4", nil)
	if strings.Contains(dora.Body.String(), "Frações") {
		t.Fatal("outra turma viu o catálogo")
	}
	post("carla", "3", url.Values{"acao": {"copiar_materia"}, "catalogo": {"1"}, "disciplina": {"3"}}, 400)
	post("bruno", "2", url.Values{"acao": {"copiar_materia"}, "catalogo": {"1"}, "disciplina": {"2"}}, 303)
	var status, notes string
	if err = a.db.QueryRow(`SELECT situacao,observacoes FROM estudo_materias WHERE disciplina=2 AND nome='Frações'`).Scan(&status, &notes); err != nil || status != "Pendente" || notes != "" {
		t.Fatalf("cópia deve iniciar privada: %q %q %v", status, notes, err)
	}
	if w := call("bruno", "/acompanhamento?filho=1", nil); w.Code != 404 {
		t.Fatalf("acesso a outra criança: %d", w.Code)
	}
	post("ana", "1", url.Values{"acao": {"situacao"}, "materia": {"1"}, "situacao": {"Estudada"}, "observacoes": {"Dificuldade privada"}}, 303)
	ana := call("ana", "/acompanhamento?filho=1", nil)
	for _, s := range []string{"Frações", "Dificuldade privada", "Dever de Ana", "EF04MA09", "1º bimestre", "prazo 03/02/2027", "1 disciplina estudada", "1 matéria iniciada ou estudada", "0 aprendidas"} {
		if !strings.Contains(ana.Body.String(), s) {
			t.Fatalf("faltou %q no painel", s)
		}
	}
	for _, parameter := range []string{"periodo", "bimestre"} {
		selected := call("ana", "/acompanhamento?filho=1&"+parameter+"=1", nil)
		if selected.Code != 200 || !strings.Contains(selected.Body.String(), "28/04/2027") {
			t.Fatalf("filtro %s: %d %s", parameter, selected.Code, selected.Body.String())
		}
	}
	suggestions := call("ana", "/bncc-sugestoes?busca=EF04MA09", nil)
	if suggestions.Code != 200 || !strings.Contains(suggestions.Body.String(), "EF04MA09") {
		t.Fatalf("sugestões BNCC: %d %s", suggestions.Code, suggestions.Body.String())
	}
	post("ana", "1", url.Values{"acao": {"materia"}, "disciplina": {"1"}, "nome": {"Números racionais"}, "codigo_bncc": {"EF04MA09"}}, 303)
	var associations int
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_materia_bncc b JOIN estudo_materias m ON m.id=b.materia WHERE m.nome='Números racionais' AND b.codigo='EF04MA09'`).Scan(&associations); err != nil || associations != 1 {
		t.Fatalf("associação ao cadastrar: %d %v", associations, err)
	}
	post("ana", "1", url.Values{"acao": {"materia"}, "disciplina": {"1"}, "nome": {"Código inválido"}, "codigo_bncc": {"EF04MA99"}}, 400)
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_materias WHERE nome='Código inválido'`).Scan(&associations); err != nil || associations != 0 {
		t.Fatal("matéria inválida foi criada")
	}
	if w := call("bruno", "/bncc?filho=2&materia=1", nil); w.Code != 404 {
		t.Fatalf("seleção de matéria de outra família: %d", w.Code)
	}
	if w := call("ana", "/bncc?filho=1&materia=1&busca=EF04MA09", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `value="1" selected`) {
		t.Fatalf("matéria não pré-selecionada: %d", w.Code)
	}
}

func TestMigracaoCatalogoPreservaConteudo(t *testing.T) {
	path := t.TempDir() + "/db"
	a, err := openApp(path, "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec(`INSERT INTO escolas(nome) VALUES('E'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO turmas(id,escola,letivo,nivel,nome) VALUES(1,1,1,'4','A'); DROP TABLE estudo_catalogo_materias; CREATE TABLE estudo_catalogo_materias(id INTEGER PRIMARY KEY,turma INTEGER NOT NULL REFERENCES turmas(id),disciplina TEXT NOT NULL COLLATE NOCASE,nome TEXT NOT NULL COLLATE NOCASE,UNIQUE(turma,disciplina,nome)); INSERT INTO estudo_catalogo_materias(id,turma,disciplina,nome) VALUES(1,1,'Matemática','Frações');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err = openApp(path, "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	var nome, turno string
	if err = a.db.QueryRow(`SELECT nome,turno FROM estudo_catalogo_materias WHERE id=1`).Scan(&nome, &turno); err != nil || nome != "Frações" || turno != "" {
		t.Fatalf("migração: %q %q %v", nome, turno, err)
	}
	if _, err = a.db.Exec(`INSERT INTO estudo_catalogo_materias(turma,turno,disciplina,nome) VALUES(1,'Manhã','Matemática','Frações'),(1,'Tarde','Matemática','Frações')`); err != nil {
		t.Fatalf("turnos independentes: %v", err)
	}
}
