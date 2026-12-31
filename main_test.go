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
	request("/escolas?novo", "", 200, `<select name="tipo">`)
	request("/escolas?novo", "nome=Alfa&estado=Ativa&tipo=invalido", 200, "Confira")
	request("/escolas?novo", "nome=Alfa&estado=Ativa&tipo=Ensino+fundamental", 303, "")
	request("/escolas?id=1", "", 200, "selected>Ensino fundamental")
	request("/escolas", "", 200, `aria-label="Editar escola — Alfa"`)
	if _, err := a.db.Exec("UPDATE escolas SET tipo='Balé' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	request("/escolas?id=1", "", 200, "selected>Balé")
	request("/escolas?id=1", "nome=Alfa&estado=Ativa&tipo=Balé", 303, "")
	request("/escolas?novo", "nome=Beta&estado=Ativa&tipo=Balé", 200, "Confira")
	request("/escolas?novo", "nome=Beta&estado=Ativa", 303, "")
	request("/anos?novo", "ano=2026&estado=Planejado&inicio=2026-12-01&fim=2026-01-01", 200, "posterior")
	request("/anos?novo", "ano=2026&estado=Planejado&inicio=2026-01-01&fim=2026-12-01", 303, "")
	data := "filho=1&letivo=1&nivel=Basico&inicio=2026-03-01&escola="
	request("/matriculas?novo", data+"99&estado=Ativa", 200, "inválido")
	request("/matriculas?novo", "", 200, `<select name="turno">`)
	request("/matriculas?novo", data+"1&estado=Ativa&turno=Invalido", 200, "Confira")
	request("/matriculas?novo", data+"1&estado=Ativa&turno=Manhã", 303, "")
	request("/matriculas?id=1", "", 200, "selected>Manhã")
	if _, err := a.db.Exec("UPDATE matriculas SET turno='Matutino' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	request("/matriculas?id=1", "", 200, "selected>Matutino")
	request("/matriculas?id=1", data+"1&estado=Ativa&turno=Matutino", 303, "")
	request("/matriculas?novo", data+"2&estado=Ativa", 303, "")
	request("/matriculas?novo", data+"2&estado=Ativa", 200, "igual")
	request("/filhos", "", 200, `data-label="Matrículas">2</td>`)
	request("/matriculas?id=1", data+"1&estado=Transferida", 303, "")
	for _, p := range []string{"filhos", "anos", "escolas"} {
		request("/"+p+"?id=1&excluir", "confirmar=sim", 200, "preservado")
	}
	request("/professores?novo", "nome=Clara", 303, "")
	request("/materias?novo", "matricula=1&nome=Artes&professor=99", 200, "inválido")
	request("/materias?novo", "matricula=1&nome=Artes&professor=1", 303, "")
	request("/materias?novo", "matricula=1&nome=Física", 303, "")
	request("/materias?id=2", "", 200, "Física")
	request("/materias?id=2", "matricula=1&nome=Física&professor=1", 303, "")
	request("/professores?id=1&excluir", "confirmar=sim", 200, "preservado")
	request("/professores?id=1", "nome=Clara+Lima", 303, "")
	request("/materias", "", 200, "Clara Lima")
	slot := "&dia=Segunda-feira&inicio=08:00&fim=09:00"
	request("/aulas?novo", "materia=1&dia=Outro", 200, "Confira")
	request("/aulas?novo", "materia=1&dia=Domingo&inicio=10:00&fim=09:00", 200, "término")
	request("/aulas?novo", "materia=1"+slot, 303, "")
	request("/aulas?id=1", "materia=1"+slot, 303, "")
	request("/aulas?novo", "materia=2"+slot, 200, "nesse horário")
	request("/aulas?novo", "materia=1&dia=Quinta-feira", 303, "")
	request("/aulas?matricula=1", "", 200, "Clara Lima")
	request("/aulas?matricula=2", "", 200, "Nenhuma aula")
	request("/materias?id=1&excluir", "confirmar=sim", 200, "preservado")
	request("/matriculas?id=1&excluir", "confirmar=sim", 200, "preservado")
	request("/aulas?id=2&excluir", "confirmar=sim", 303, "")
	request("/dias?novo", "matricula=1&data=2026-05-08&frequencia=Falta+programada&motivo=Viagem", 303, "")
	request("/dias?novo", "matricula=1&data=2026-05-08&frequencia=Presente&motivo=Viagem", 200, "Já existe")
	request("/dias?novo", "matricula=2&data=2026-05-08&frequencia=Falta&motivo=Doença", 303, "")
	request("/dias?abrir=1", "", 200, "Viagem")

	item := "dia_id=1&tipo=Estudo+ou+revisão&titulo=Revisar+cores&data=2026-05-10&hora=14:00&estado=Pendente&materia=1"
	request("/agenda?novo", strings.Replace(item, "dia_id=1", "dia_id=2", 1), 200, "pertença")
	request("/agenda?novo", strings.Replace(item, "05-10", "02-30", 1), 200, "Confira")
	request("/dias?id=2&excluir", "confirmar=sim", 303, "")
	request("/agenda?novo", item, 303, "")
	request("/agenda?novo", "dia_id=1&tipo=Recado&titulo=Uniforme&data=2026-05-11&estado=Ciente", 303, "")
	request("/agenda?matricula=2", "", 200, "Nenhum item")
	request("/agenda?tipo=Recado&estado=Ciente", "", 200, "Uniforme")
	request("/agenda?tipo=Recado&estado=Pendente", "", 200, "Nenhum item")
	request("/agenda?id=1", item+"&detalhes=Páginas+10+a+14", 303, "")
	request("/agenda?id=2&excluir", "confirmar=sim", 303, "")
	request("/agenda?tipo=Recado", "", 200, "Nenhum item")
	request("/sair", "sair=1", 303, "")
	request("/", "", 303, "")
	a.db.Close()
	a, err = openApp(path, password)
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	login()
	request("/", "", 200, "Pendências")
	request("/matriculas", "", 200, "Transferida")
	request("/aulas", "", 200, "08:00")
	request("/agenda", "", 200, "Páginas 10 a 14")
	request("/matriculas", "", 200, "Beta")
	request("/matriculas?id=1", "", 200, "selected")
	request("/matriculas?id=2&excluir", "", 200, "Confirmar")
	request("/matriculas?id=2&excluir", "confirmar=sim", 303, "")
	request("/escolas?id=2&excluir", "confirmar=sim", 303, "")
	request("/escolas?id=2", "", 404, "")
}
