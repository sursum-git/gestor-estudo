package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestLinkTarefaLoginEPermissoes(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-123")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'),(2,1,1,'4','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-01-10'),(2,'2027-01-10'); INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Tarefa de Ana','Conteúdo privado','2027-01-12','','Pendente'),(2,2,'Lição de casa','Tarefa de Beto','','2027-01-12','','Pendente'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','s',x'00',1),('outro','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, data, session string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if session != "" {
			r.AddCookie(&http.Cookie{Name: "sessao", Value: session})
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	w := request("GET", "/tarefa?id=1", "", "")
	if w.Code != 303 || w.Header().Get("Location") != "/login?retorno=%2Ftarefa%3Fid%3D1" {
		t.Fatalf("redirecionamento: %d %s", w.Code, w.Header().Get("Location"))
	}
	loginURL := w.Header().Get("Location")
	w = request("GET", loginURL, "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="retorno" value="/tarefa?id=1"`) {
		t.Fatalf("formulário não preserva destino: %d", w.Code)
	}
	w = request("POST", "/login", url.Values{"usuario": {"admin"}, "senha": {"errada"}, "retorno": {"/tarefa?id=1"}}.Encode(), "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `name="retorno" value="/tarefa?id=1"`) {
		t.Fatal("login errado perdeu destino")
	}
	w = request("POST", "/login", url.Values{"usuario": {"admin"}, "senha": {"senha-ficticia-123"}, "retorno": {"/tarefa?id=1"}}.Encode(), "")
	if w.Code != 303 || w.Header().Get("Location") != "/tarefa?id=1" {
		t.Fatalf("retorno do login: %d %s", w.Code, w.Header().Get("Location"))
	}
	admin := w.Result().Cookies()[0].Value
	w = request("GET", "/tarefa?id=1", "", admin)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Tarefa de Ana") {
		t.Fatalf("admin não abriu tarefa: %d", w.Code)
	}
	a.sessions["pai"] = session{User: identity{ID: 1, Version: 1, Name: "pai", Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	a.sessions["outro"] = session{User: identity{ID: 2, Version: 1, Name: "outro", Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	w = request("GET", "/tarefa?id=1", "", "pai")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Conteúdo privado") {
		t.Fatalf("responsável autorizado: %d %s", w.Code, w.Body.String())
	}
	w = request("GET", "/tarefa?id=1", "", "outro")
	if w.Code != 404 || strings.Contains(w.Body.String(), "Conteúdo privado") {
		t.Fatalf("vazamento entre famílias: %d", w.Code)
	}
	for _, target := range []string{"https://example.com/tarefa?id=1", "//example.com/tarefa?id=1", "/tarefa?id=1&x=2", "/tarefa?id=1&id=2", "/tarefa?id=-1", "/agenda?id=1", "/tarefa%2f..%2f? id=1"} {
		if safeTaskReturn(target) != "" {
			t.Fatalf("retorno inseguro aceito: %q", target)
		}
	}
}

func TestTaskEmailURL(t *testing.T) {
	if got := taskEmailURL("https://estudos.example.com/", 42); got != "https://estudos.example.com/tarefa?id=42" {
		t.Fatalf("link inválido: %s", got)
	}
	for _, raw := range []string{"", "http://estudos.example.com", "https://user@example.com", "https://example.com/path", "https://example.com/?x=1", "https://example.com/#x"} {
		if taskEmailURL(raw, 1) != "" {
			t.Fatalf("origem insegura aceita: %q", raw)
		}
	}
}
