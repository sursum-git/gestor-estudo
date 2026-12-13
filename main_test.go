package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestResponsavel(t *testing.T) {
	path := t.TempDir() + "/db"
	password := "senha-ficticia"
	a, err := openApp(path, password)
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	request := func(path, data string, status int, contains string) {
		t.Helper()
		method := "GET"
		if data != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), contains) || (status == 200 && !strings.Contains(w.Body.String(), "</html>")) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 && cookies[0].Value != "" {
			cookie = cookies[0]
		}
	}
	login := func() { request("/login", "senha="+password, 303, "") }
	request("/filhos", "", 303, "")
	request("/login", "", 200, "Senha")
	request("/login", "senha=errada", 200, "incorreta")
	login()
	request("/", "", 200, "Cadastrar filho")
	for _, s := range sections {
		request("/"+s.Key, "", 200, "Nenhum")
		request("/"+s.Key+"?novo", "", 200, "Salvar")
	}
	request("/filhos?novo", "nome=+", 200, "Confira")
	request("/filhos?novo", "nome=Ana&notas="+url.QueryEscape("<script>"), 303, "")
	request("/filhos?id=1", "", 200, "&lt;script&gt;")
	request("/escolas?novo", "nome=Alfa&estado=Ativa", 303, "")
	request("/escolas?novo", "nome=Beta&estado=Ativa", 303, "")
	request("/anos?novo", "ano=2026&estado=Planejado&inicio=2026-12-01&fim=2026-01-01", 200, "posterior")
	request("/anos?novo", "ano=2026&estado=Planejado&inicio=2026-01-01&fim=2026-12-01", 303, "")
	data := "filho=1&letivo=1&nivel=Basico&inicio=2026-03-01&escola="
	request("/matriculas?novo", data+"99&estado=Ativa", 200, "inválido")
	request("/matriculas?novo", data+"1&estado=Ativa", 303, "")
	request("/matriculas?novo", data+"2&estado=Ativa", 303, "")
	request("/matriculas?novo", data+"2&estado=Ativa", 200, "igual")
	request("/filhos", "", 200, "<td>2</td>")
	request("/matriculas?id=1", data+"1&estado=Transferida", 303, "")
	for _, p := range []string{"filhos", "anos", "escolas"} {
		request("/"+p+"?id=1&excluir", "confirmar=sim", 200, "preservado")
	}
	request("/sair", "sair=1", 303, "")
	request("/", "", 303, "")
	a.db.Close()
	a, err = openApp(path, password)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	login()
	request("/", "", 200, "Transferida")
	request("/matriculas", "", 200, "Beta")
	request("/matriculas?id=1", "", 200, "selected")
	request("/matriculas?id=2&excluir", "", 200, "Confirmar")
	request("/matriculas?id=2&excluir", "confirmar=sim", 303, "")
	request("/escolas?id=2&excluir", "confirmar=sim", 303, "")
	request("/escolas?id=2", "", 404, "")
}
