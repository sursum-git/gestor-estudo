package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMatriculaComTurmaCriaGrupoCompartilhado(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	login := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("senha=teste-administrador"))
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, login)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", w.Code)
	}
	r := httptest.NewRequest(http.MethodPost, "/matriculas?novo", strings.NewReader("filho=1&escola=1&letivo=1&nivel=5%C2%BA+ano&turma=A&inicio=2026-02-01&estado=Ativa"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(w.Result().Cookies()[0])
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("matrícula: %d %s", w.Code, w.Body.String())
	}
	var class sql.NullInt64
	if err = a.db.QueryRow("SELECT turma_id FROM matriculas WHERE id=1").Scan(&class); err != nil || !class.Valid {
		t.Fatalf("turma compartilhada: %#v %v", class, err)
	}
}

func TestAgendaCompartilhadaMostraItensDaTurmaDoResponsavel(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()

	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5º ano','A',1,'2026-02-01','Ativa');
 INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora) VALUES(1,0,'Lição de casa','Exercícios 3 e 4','Matemática','Caderno','2026-03-10','');`)
	if err != nil {
		t.Fatal(err)
	}

	h := a.routes()
	call := func(c *http.Cookie, path, data string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if data != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(user, password string) *http.Cookie {
		w := call(nil, "/login", "usuario="+url.QueryEscape(user)+"&senha="+url.QueryEscape(password))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("login %s: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	w := call(admin, "/usuarios", "usuario=mae&senha=teste-responsavel&perfil=Respons%C3%A1vel&ativo=on&filho=1")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("conta: %d %s", w.Code, w.Body.String())
	}

	parent := login("mae", "teste-responsavel")
	w = call(parent, "/compartilhado", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Exercícios 3 e 4") || !strings.Contains(w.Body.String(), "Turma A") {
		t.Fatalf("agenda compartilhada: %d %s", w.Code, w.Body.String())
	}
	w = call(parent, "/", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `href="/compartilhado"`) {
		t.Fatalf("atalho da agenda compartilhada: %d %s", w.Code, w.Body.String())
	}
	if _, err = a.db.Exec("UPDATE matriculas SET estado='Transferida' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if w = call(parent, "/compartilhado", ""); w.Code != http.StatusNotFound {
		t.Fatalf("turma encerrada: %d %s", w.Code, w.Body.String())
	}
}

func TestResponsavelPublicaItemParaSuaTurma(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5º ano','A',1,'2026-02-01','Ativa');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, path, data string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if data != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(user, password string) *http.Cookie {
		w := call(nil, "/login", "usuario="+url.QueryEscape(user)+"&senha="+url.QueryEscape(password))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("login %s: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	if w := call(admin, "/usuarios", "usuario=mae&senha=teste-responsavel&perfil=Respons%C3%A1vel&ativo=on&filho=1"); w.Code != http.StatusSeeOther {
		t.Fatalf("conta: %d %s", w.Code, w.Body.String())
	}

	w := call(login("mae", "teste-responsavel"), "/compartilhado?turma=1", "tipo=Lição+de+casa&titulo=Exercícios+3+e+4&disciplina=Matemática&detalhes=Caderno&data=2026-03-10")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("publicação: %d %s", w.Code, w.Body.String())
	}
	var title, author string
	if err = a.db.QueryRow("SELECT titulo,CAST(autor AS TEXT) FROM agenda_turma").Scan(&title, &author); err != nil || title != "Exercícios 3 e 4" || author != "1" {
		t.Fatalf("item compartilhado: %q %q %v", title, author, err)
	}
}

func TestResponsavelCopiaItemDaTurmaParaODiaDoFilho(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5º ano','A',1,'2026-02-01','Ativa');
 INSERT INTO materias(matricula,nome) VALUES(1,'Matemática');
 INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora) VALUES(1,0,'Lição de casa','Exercícios 3 e 4','Matemática','Caderno','2026-03-10','14:00');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, path, data string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if data != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(user, password string) *http.Cookie {
		w := call(nil, "/login", "usuario="+url.QueryEscape(user)+"&senha="+url.QueryEscape(password))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("login %s: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	if w := call(admin, "/usuarios", "usuario=mae&senha=teste-responsavel&perfil=Respons%C3%A1vel&ativo=on&filho=1"); w.Code != http.StatusSeeOther {
		t.Fatalf("conta: %d %s", w.Code, w.Body.String())
	}
	w := call(login("mae", "teste-responsavel"), "/compartilhado?turma=1", "copiar=1&matricula=1")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("cópia: %d %s", w.Code, w.Body.String())
	}
	var title, subject, date, hour string
	if err = a.db.QueryRow(`SELECT i.titulo,t.nome,d.data,i.hora FROM agenda i JOIN dias d ON d.id=i.dia_id JOIN materias t ON t.id=i.materia`).Scan(&title, &subject, &date, &hour); err != nil || title != "Exercícios 3 e 4" || subject != "Matemática" || date != "2026-03-10" || hour != "14:00" {
		t.Fatalf("cópia do item: %q %q %q %q %v", title, subject, date, hour, err)
	}
}

func TestCopiaPreservaDisciplinaNaoCadastrada(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Beto'); INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-01-01','2026-12-31','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5 ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5 ano','A',1,'2026-01-01','Ativa');
 INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','sal',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1);
 INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora) VALUES(1,0,'Lição de casa','Leitura','Português','Ler capítulo','2026-05-12','');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.copySharedItem(identity{ID: 1, Version: 1, Role: "Responsável"}, "1", 1, 1); err != nil {
		t.Fatal(err)
	}
	var details string
	if err = a.db.QueryRow("SELECT detalhes FROM agenda").Scan(&details); err != nil || !strings.Contains(details, "Português") || !strings.Contains(details, "Ler capítulo") {
		t.Fatalf("disciplina perdida: %q %v", details, err)
	}
}

func TestResponsavelConfirmaItemDaSuaTurmaUmaVez(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5º ano','A',1,'2026-02-01','Ativa');
 INSERT INTO agenda_turma(turma,autor,tipo,titulo,data) VALUES(1,0,'Recado','Uniforme','2026-03-10');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, path, data string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if data != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(user, password string) *http.Cookie {
		w := call(nil, "/login", "usuario="+url.QueryEscape(user)+"&senha="+url.QueryEscape(password))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("login %s: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	if w := call(admin, "/usuarios", "usuario=mae&senha=teste-responsavel&perfil=Respons%C3%A1vel&ativo=on&filho=1"); w.Code != http.StatusSeeOther {
		t.Fatalf("conta: %d %s", w.Code, w.Body.String())
	}
	parent := login("mae", "teste-responsavel")
	for range 2 {
		if w := call(parent, "/compartilhado?turma=1", "confirmar=1"); w.Code != http.StatusSeeOther {
			t.Fatalf("confirmação: %d %s", w.Code, w.Body.String())
		}
	}
	var count int
	if err = a.db.QueryRow("SELECT count(*) FROM agenda_turma_confirmacoes WHERE item=1 AND usuario=1").Scan(&count); err != nil || count != 1 {
		t.Fatalf("confirmações: %d %v", count, err)
	}
}

func TestProfessoraPublicaSomenteNasTurmasVinculadas(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A'),(1,1,'5º ano','B');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, path, data string) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodGet
		if data != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(user, password string) *http.Cookie {
		w := call(nil, "/login", "usuario="+url.QueryEscape(user)+"&senha="+url.QueryEscape(password))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("login %s: %d %s", user, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	if w := call(admin, "/usuarios", "usuario=professora&senha=teste-professora&perfil=Professor+particular&ativo=on&turma=1"); w.Code != http.StatusSeeOther {
		t.Fatalf("conta da professora: %d %s", w.Code, w.Body.String())
	}
	teacher := login("professora", "teste-professora")
	if w := call(teacher, "/compartilhado?turma=1", "tipo=Recado&titulo=Uniforme&data=2026-03-10"); w.Code != http.StatusSeeOther {
		t.Fatalf("publicação na turma vinculada: %d %s", w.Code, w.Body.String())
	}
	if w := call(teacher, "/compartilhado?turma=2", "tipo=Recado&titulo=Outro&data=2026-03-10"); w.Code != http.StatusNotFound {
		t.Fatalf("publicação fora da turma: %d %s", w.Code, w.Body.String())
	}
}

func TestModeracaoDaAgendaCompartilhada(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	salt := "teste-salt"
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto');
 INSERT INTO escolas(nome,estado) VALUES('Escola','Ativa'); INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Em andamento');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'5º ano','A');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'5º ano','A',1,'2026-02-01','Ativa'),(2,1,1,'5º ano','A',1,'2026-02-01','Ativa');
 INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('mae','Responsável',?,?,1),('pai','Responsável',?,?,1);
 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);
 INSERT INTO agenda_turma(turma,autor,tipo,titulo,data) VALUES(1,1,'Recado','Uniforme','2026-03-10');`, salt, keyFor("teste-mae", salt), salt, keyFor("teste-pai", salt))
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, data string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/compartilhado?turma=1", strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(name, password string) *http.Cookie {
		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("usuario="+url.QueryEscape(name)+"&senha="+url.QueryEscape(password)))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 303 {
			t.Fatalf("login %s: %d", name, w.Code)
		}
		return w.Result().Cookies()[0]
	}
	mother, father, admin := login("mae", "teste-mae"), login("pai", "teste-pai"), login("admin", "teste-administrador")
	if w := call(mother, "editar=1&tipo=Recado&titulo=Uniforme+azul&data=2026-03-10"); w.Code != 303 {
		t.Fatalf("edição: %d %s", w.Code, w.Body.String())
	}
	var received, self int
	if err = a.db.QueryRow("SELECT count(*) FROM notificacoes WHERE usuario=2 AND turma=1 AND mensagem='Item alterado: Uniforme azul' AND lida=0").Scan(&received); err != nil || received != 1 {
		t.Fatalf("notificação do outro responsável: %d %v", received, err)
	}
	if err = a.db.QueryRow("SELECT count(*) FROM notificacoes WHERE usuario=1").Scan(&self); err != nil || self != 0 {
		t.Fatalf("notificação ao autor: %d %v", self, err)
	}
	if w := call(father, "ler=1"); w.Code != 303 {
		t.Fatalf("marcar lida: %d", w.Code)
	}
	if err = a.db.QueryRow("SELECT count(*) FROM notificacoes WHERE usuario=2 AND lida=0").Scan(&received); err != nil || received != 0 {
		t.Fatalf("notificação não foi marcada como lida: %d %v", received, err)
	}
	if w := call(father, "editar=1&tipo=Recado&titulo=Outro&data=2026-03-10"); w.Code != 403 {
		t.Fatalf("edição de terceiro: %d %s", w.Code, w.Body.String())
	}
	if w := call(father, "sinalizar=1&motivo=Conferir+a+cor"); w.Code != 303 {
		t.Fatalf("sinalização: %d %s", w.Code, w.Body.String())
	}
	if w := call(admin, "resolver=1"); w.Code != 303 {
		t.Fatalf("resolução: %d %s", w.Code, w.Body.String())
	}
	var title, state string
	if err = a.db.QueryRow("SELECT i.titulo,s.estado FROM agenda_turma i JOIN agenda_turma_sinalizacoes s ON s.item=i.id").Scan(&title, &state); err != nil || title != "Uniforme azul" || state != "Resolvida" {
		t.Fatalf("moderação: %q %q %v", title, state, err)
	}
}
