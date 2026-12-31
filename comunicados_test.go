package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFluxoComunicadoComImagemHistoricoETarefa(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'),('Celia'); INSERT INTO escolas(nome) VALUES('Escola A'),('Escola B'); INSERT INTO anos(ano) VALUES('2026');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5','A'),(2,1,'5','B');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5','A',1,'2026-01-01','Ativa'),(2,2,1,'5','B',2,'2026-01-01','Ativa'),(3,1,1,'5','A',1,'2026-01-01','Ativa');
 INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('ana','Responsável','s',x'00',1),('beto','Responsável','s',x'00',1),('celia','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3);`)
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]int{"ana": 1, "beto": 2, "celia": 3} {
		a.sessions[name] = session{User: identity{ID: id, Version: 1, Name: name, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	}
	call := func(user, method, path, body, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		r.AddCookie(&http.Cookie{Name: "sessao", Value: user})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	form := "application/x-www-form-urlencoded"
	if w := call("ana", "POST", "/comunicados", "acao=criar&matricula=1&publico=turma&data=2026-05-10&titulo=Aviso&texto=Original", form); w.Code != 303 {
		t.Fatalf("criar %d %s", w.Code, w.Body.String())
	}
	if err = a.createNotice(identity{ID: 2, Version: 1, Role: "Responsável"}, noticeCommand{Enrollment: "1", Scope: "turma", Date: "2026-05-10", Title: "Inválido"}); err == nil {
		t.Fatal("serviço permitiu criar comunicado com matrícula de outra família")
	}
	if _, err = a.getNoticeDetail(identity{ID: 2, Version: 1, Role: "Responsável"}, 1); err == nil {
		t.Fatal("serviço consultou comunicado de outra escola")
	}
	if err = a.updateNotice(identity{ID: 2, Version: 1, Role: "Responsável"}, 1, "Intruso"); err == nil {
		t.Fatal("serviço permitiu acesso a comunicado de outra escola")
	}
	if err = a.createNoticeTask(identity{ID: 3, Version: 1, Role: "Responsável"}, 1, noticeTask{Enrollment: "1", Day: "2026-05-10", Title: "Intruso", Kind: "Lição de casa"}); err == nil {
		t.Fatal("serviço permitiu criar tarefa na matrícula de outra família")
	}
	if w := call("beto", "GET", "/comunicados?id=1", "", form); w.Code != 404 {
		t.Fatalf("vazamento comunicado: %d", w.Code)
	}
	if w := call("beto", "POST", "/comunicados?id=1", "acao=atualizar&texto=Intruso", form); w.Code != 404 {
		t.Fatalf("atualização de outra escola: %d", w.Code)
	}
	if w := call("ana", "POST", "/comunicados?id=1", "acao=atualizar&texto=Atualizado", form); w.Code != 303 {
		t.Fatalf("atualizar %d %s", w.Code, w.Body.String())
	}
	if w := call("ana", "POST", "/comunicados?id=1", "acao=tarefa&matricula=1&dia=2026-05-10&prazo=2026-05-12&tipo=Li%C3%A7%C3%A3o+de+casa&titulo=Estudar", form); w.Code != 303 {
		t.Fatalf("tarefa %d %s", w.Code, w.Body.String())
	}
	if w := call("celia", "GET", "/comunicados?id=1", "", form); w.Code != 200 || !strings.Contains(w.Body.String(), "Atualizado") || strings.Contains(w.Body.String(), "Estudar") {
		t.Fatalf("outra família deve ver comunicado sem tarefa privada: %d %s", w.Code, w.Body.String())
	}
	if w := call("celia", "POST", "/comunicados?id=1", "acao=atualizar&texto=Intruso", form); w.Code != http.StatusForbidden {
		t.Fatalf("outra família não pode alterar comunicado: %d", w.Code)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err = a.saveNoticeImage(identity{ID: 2, Version: 1, Role: "Responsável"}, 1, encoded.Bytes()); err == nil {
		t.Fatal("serviço aceitou anexo de outra escola")
	}
	if err = a.saveNoticeImage(identity{ID: 3, Version: 1, Role: "Responsável"}, 1, encoded.Bytes()); err == nil {
		t.Fatal("serviço aceitou anexo de outro autor")
	}
	if err = a.saveNoticeImage(identity{ID: 1, Version: 1, Role: "Responsável"}, 1, []byte("imagem inválida")); err == nil {
		t.Fatal("serviço aceitou imagem inválida")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, e := writer.CreateFormFile("imagem", "teste.png")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = file.Write(encoded.Bytes()); e != nil {
		t.Fatal(e)
	}
	if e = writer.Close(); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/comunicado-imagem?comunicado=1", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "sessao", Value: "ana"})
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 303 {
		t.Fatalf("imagem %d %s", w.Code, w.Body.String())
	}
	if _, err = a.getNoticeImage(identity{ID: 2, Version: 1, Role: "Responsável"}, "1"); err == nil {
		t.Fatal("serviço expôs imagem para outra escola")
	}
	if _, err = a.getNoticeImage(identity{ID: 3, Version: 1, Role: "Responsável"}, "1"); err != nil {
		t.Fatalf("serviço negou imagem à mesma turma: %v", err)
	}
	if w := call("beto", "GET", "/comunicado-imagem?id=1", "", form); w.Code != 404 {
		t.Fatalf("vazamento imagem: %d", w.Code)
	}
	if w := call("ana", "GET", "/comunicado-imagem?id=1", "", form); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), encoded.Bytes()) {
		t.Fatalf("imagem autorizada: %d", w.Code)
	}
	if w := call("ana", "GET", "/comunicados?id=1", "", form); w.Code != 200 || !strings.Contains(w.Body.String(), "Atualizado") || !strings.Contains(w.Body.String(), "Original") || !strings.Contains(w.Body.String(), "Estudar") {
		t.Fatalf("detalhes: %d %s", w.Code, w.Body.String())
	}
	if w := call("ana", "GET", "/agenda?filho=1", "", form); w.Code != 200 || !strings.Contains(w.Body.String(), "Ver comunicado de origem") {
		t.Fatalf("vínculo na agenda: %d %s", w.Code, w.Body.String())
	}
	if _, err = a.db.Exec("DELETE FROM agenda WHERE id=1"); err != nil {
		t.Fatalf("exclusão de tarefa vinculada: %v", err)
	}
	var remaining int
	if err = a.db.QueryRow("SELECT count(*) FROM comunicados WHERE id=1").Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("comunicado deve permanecer: %d %v", remaining, err)
	}
}

func TestProfessorPublicaSomenteEscolaDaTurmaVinculada(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO escolas(nome) VALUES('A'),('B'); INSERT INTO anos(ano) VALUES('2026'); INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5','A'),(2,1,'5','B'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('prof','Professor particular','s',x'00',1); INSERT INTO turma_professor(usuario,turma) VALUES(1,1);`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["prof"] = session{User: identity{ID: 1, Version: 1, Name: "prof", Role: "Professor particular"}, Expires: time.Now().Add(time.Hour)}
	call := func(data string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/comunicados", strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "sessao", Value: "prof"})
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	if w := call("acao=criar&turma_professor=1&publico=escola&data=2026-05-10&titulo=Aviso"); w.Code != 303 {
		t.Fatalf("criação: %d %s", w.Code, w.Body.String())
	}
	if w := call("acao=criar&turma_professor=2&publico=escola&data=2026-05-10&titulo=Outro"); w.Code != 404 {
		t.Fatalf("acesso a outra escola: %d", w.Code)
	}
	ok, err := a.canReadNotice(identity{ID: 1, Version: 1, Role: "Professor particular"}, 1)
	if err != nil || !ok {
		t.Fatalf("professor não lê comunicado da escola: %v %v", ok, err)
	}
}

func TestTelaComunicadosDisponivelParaAdministrador(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.sessions["teste"] = session{User: identity{ID: 0, Name: "admin", Role: "Administrador"}, Expires: time.Now().Add(time.Hour)}
	r := httptest.NewRequest(http.MethodGet, "/comunicados", nil)
	r.AddCookie(&http.Cookie{Name: "sessao", Value: "teste"})
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Comunicados") {
		t.Fatalf("tela: %d %s", w.Code, w.Body.String())
	}
}

func TestAcessoComunicadosRespeitaEscolaETurma(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'),('Cris');
 INSERT INTO escolas(nome) VALUES('Primeira'),('Segunda'); INSERT INTO anos(ano) VALUES('2026');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5','A'),(1,1,'5','B'),(2,1,'5','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5','A',1,'2026-01-01','Ativa'),(2,1,1,'5','B',2,'2026-01-01','Ativa'),(3,2,1,'5','A',3,'2026-01-01','Ativa');
 INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('ana','Responsável','s',x'00',1),('beto','Responsável','s',x'00',1),('cris','Responsável','s',x'00',1);
 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3);
 INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(1,1,'2026-05-10','Turma','Texto',0),(1,NULL,'2026-05-10','Escola','Texto',0);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		user, notice int
		allowed      bool
	}{{1, 1, true}, {2, 1, false}, {3, 1, false}, {1, 2, true}, {2, 2, true}, {3, 2, false}} {
		got, err := a.canReadNotice(identity{ID: tc.user, Version: 1, Role: "Responsável"}, tc.notice)
		if err != nil || got != tc.allowed {
			t.Fatalf("usuário %d comunicado %d: %v, %v", tc.user, tc.notice, got, err)
		}
	}
}

func TestComunicadosPreservamAudienciaEHistorico(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO escolas(nome) VALUES('Escola');
 INSERT INTO anos(ano) VALUES('2026');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5 ano','A');
 INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(1,1,'2026-05-10','Mudança','Novo horário',0);
 INSERT INTO comunicado_revisoes(comunicado,texto,autor) VALUES(1,'Horário anterior',0);`)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = a.db.QueryRow(`SELECT count(*) FROM comunicados c JOIN comunicado_revisoes r ON r.comunicado=c.id WHERE c.turma=1 AND r.texto='Horário anterior'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("histórico não preservado: %d %v", count, err)
	}
}
