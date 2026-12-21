package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAcessoPorFilho(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "teste-administrador")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome,nascimento,notas) VALUES('Ana','2015-03-22','privado'),('Beto','','');
 INSERT INTO escolas(nome,tipo,telefone,email,endereco,site,coordenacao,estado,notas) VALUES('Escola','','','','','','','Ativa','');
 INSERT INTO anos(ano,inicio,fim,estado) VALUES('2026','2026-02-01','2026-12-01','Planejado');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turno,numero,inicio,fim,estado) VALUES
 (1,1,1,'Ensino','','','','2026-02-01','','Ativa'),(2,1,1,'Ensino','','','','2026-02-01','','Ativa');
 INSERT INTO materias(matricula,nome,professor) VALUES(1,'Artes',NULL),(2,'Segredo',NULL);
 INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Segunda-feira','',''),(2,'Terça-feira','','');
 INSERT INTO dias(matricula,data,historico) VALUES(1,'2026-02-02','Consulta'),(2,'2026-02-02','Segredo');
 INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES
 (1,1,'Estudo ou revisão','Revisar','','','','Pendente'),(1,1,'Recado','Confidencial','','','','Ciente'),(2,2,'Recado','Segredo','','','','Ciente');
 INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado,foto,mime) VALUES
 (1,1,'Foto da agenda','Foto','','','','Ciente',x'414243','image/png'),(2,2,'Foto da agenda','Segredo','','','','Ciente',x'444546','image/png');`)
	if err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	call := func(c *http.Cookie, path, data string, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if data != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %d", path, w.Code)
		}
		return w
	}
	login := func(name, pw string) *http.Cookie {
		return call(nil, "/login", "usuario="+name+"&senha="+pw, 303).Result().Cookies()[0]
	}
	admin := login("admin", "teste-administrador")
	parentData := "usuario=mae&ativo=on&filho=1&perfil=" + url.QueryEscape("Responsável")
	call(admin, "/usuarios", parentData+"&senha=teste-responsavel", 303)
	call(admin, "/usuarios", "usuario=tutor&ativo=on&filho=1&perfil=Professor+particular&senha=teste-particular", 303)
	parent := login("mae", "teste-responsavel")
	tutor := login("tutor", "teste-particular")
	for _, c := range []*http.Cookie{parent, tutor} {
		for _, p := range readerPanels(c == parent) {
			body := call(c, "/"+p.Key, "", 200).Body.String()
			if !strings.Contains(body, "</html>") || strings.Contains(body, "Beto") || strings.Contains(body, "Segredo") {
				t.Fatal(p.Key, "erro de isolamento")
			}
		}
		call(c, "/agenda?filho=2", "", 404)
		call(c, "/usuarios", "", 404)
		call(c, "/filhos?id=1", "nome=X", 403)
		call(c, "/foto?id=5", "", 404)
		call(c, "/foto?dia=1", "x=1", 403)
	}
	if call(parent, "/foto?id=4", "", 200).Body.String() != "ABC" {
		t.Fatal("foto")
	}
	call(tutor, "/foto?id=4", "", 404)
	call(tutor, "/dias", "", 404)
	body := call(tutor, "/", "", 200).Body.String()
	if !strings.Contains(body, "Revisar") || strings.Contains(body, "Confidencial") {
		t.Fatal("agenda de estudo")
	}
	call(admin, "/usuarios?id=1", parentData+"&filho=2", 303)
	call(parent, "/", "", 303)
	parent = login("mae", "teste-responsavel")
	call(parent, "/agenda?filho=2", "", 200)
	call(admin, "/usuarios?id=1", strings.ReplaceAll(parentData, "ativo=on&", ""), 303)
	call(parent, "/foto?id=4", "", 303)
	call(nil, "/login", "usuario=mae&senha=teste-responsavel", 200)
	call(tutor, "/", "", 200)
}
