package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestIntegracaoAgendaPorFamilia(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'),(2,1,1,'4','A','2027-01-01','Ativa');
 INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'),(2,'2027-02-01'); INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Matemática');
 INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["ana"] = session{User: identity{ID: 1, Version: 1, Name: "ana", Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	a.sessions["bruno"] = session{User: identity{ID: 2, Version: 1, Name: "bruno", Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	h := sha256.Sum256([]byte("token-ana"))
	_, err = a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash) VALUES(1,1,'teste',?)`, h[:])
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, token, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "sessao", Value: cookie})
		}
		if cookie != "" && method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	created := call("POST", "/integracoes", url.Values{"acao": {"criar"}, "nome": {"API de teste"}}.Encode(), "", "ana")
	match := regexp.MustCompile(`<code>([A-Za-z0-9_-]+)</code>`).FindStringSubmatch(created.Body.String())
	if created.Code != 200 || len(match) != 2 {
		t.Fatal("chave não criada pela interface")
	}
	if w := call("GET", "/api/contexto", "", match[1], ""); w.Code != 200 {
		t.Fatal("chave criada não funciona")
	}
	if w := call("GET", "/integracoes", "", "", "ana"); strings.Contains(w.Body.String(), match[1]) {
		t.Fatal("chave reapareceu após criação")
	}
	call("POST", "/integracoes", url.Values{"acao": {"revogar"}, "id": {"2"}}.Encode(), "", "ana")
	if w := call("GET", "/api/contexto", "", match[1], ""); w.Code != 401 {
		t.Fatal("chave revogada ainda funciona")
	}
	if got := call("GET", "/api/agenda", "", "", ""); got.Code != 401 {
		t.Fatalf("sem token: %d", got.Code)
	}
	ctx := call("GET", "/api/contexto", "", "token-ana", "")
	if ctx.Code != 200 || !strings.Contains(ctx.Body.String(), "Ana") || strings.Contains(ctx.Body.String(), "Bruno") {
		t.Fatalf("isolamento: %d %s", ctx.Code, ctx.Body.String())
	}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	if tokens, err := a.listIntegrationTokens(bruno); err != nil || len(tokens) != 0 {
		t.Fatal("outra família consultou chaves")
	}
	if err = a.revokeIntegrationToken(bruno, "1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.authenticateIntegrationToken("token-ana"); !ok {
		t.Fatal("outra família revogou a chave")
	}
	if _, err = a.submitAgendaProposal(ana, propostaAgenda{Dia: 2, Tipo: "Lição de casa", Titulo: "Intruso"}); err == nil {
		t.Fatal("serviço aceitou dia de outra família")
	}
	invalid := `{"dia_id":2,"disciplina_id":2,"tipo":"Lição de casa","titulo":"Outro aluno"}`
	if w := call("POST", "/api/agenda", invalid, "token-ana", ""); w.Code != 404 {
		t.Fatalf("dia alheio: %d %s", w.Code, w.Body.String())
	}
	invalid = `{"dia_id":1,"disciplina_id":2,"tipo":"Lição de casa","titulo":"Disciplina alheia"}`
	if w := call("POST", "/api/agenda", invalid, "token-ana", ""); w.Code != 404 {
		t.Fatalf("disciplina alheia: %d %s", w.Code, w.Body.String())
	}
	body := `{"dia_id":1,"disciplina_id":1,"tipo":"Lição de casa","titulo":"Frações","detalhes":"Página 12","data":"2027-02-03"}`
	w := call("POST", "/api/agenda", body, "token-ana", "")
	if w.Code != 201 {
		t.Fatalf("criação: %d %s", w.Code, w.Body.String())
	}
	var proposal struct {
		ID int `json:"id"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	if proposals, err := a.listIntegrationProposals(bruno); err != nil || len(proposals) != 0 {
		t.Fatal("outra família consultou proposta")
	}
	if proposals, err := a.listIntegrationProposals(ana); err != nil || len(proposals) != 1 || proposals[0].Title != "Frações" {
		t.Fatal("proposta autorizada não apareceu")
	}
	if w = call("GET", "/integracoes", "", "", "ana"); w.Code != 200 || !strings.Contains(w.Body.String(), "Frações") || !strings.Contains(w.Body.String(), "Página 12") {
		t.Fatalf("tela de revisão não exibiu proposta: %d", w.Code)
	}
	if w = call("GET", "/integracoes", "", "", "bruno"); w.Code != 200 || strings.Contains(w.Body.String(), "Frações") {
		t.Fatalf("tela expôs proposta para outra família: %d", w.Code)
	}
	var count int
	if err = a.db.QueryRow(`SELECT count(*) FROM agenda`).Scan(&count); err != nil || count != 0 {
		t.Fatal("proposta entrou antes da revisão")
	}
	form := url.Values{"acao": {"aprovar"}, "id": {"1"}}.Encode()
	w = call("POST", "/integracoes", form, "", "bruno")
	if w.Code != 200 {
		t.Fatalf("revisão de outra família: %d", w.Code)
	}
	_ = a.db.QueryRow(`SELECT count(*) FROM agenda`).Scan(&count)
	if count != 0 {
		t.Fatal("outra família aprovou proposta")
	}
	w = call("POST", "/integracoes", form, "", "ana")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Item confirmado") {
		t.Fatalf("aprovação: %d %s", w.Code, w.Body.String())
	}
	_ = a.db.QueryRow(`SELECT count(*) FROM agenda WHERE titulo='Frações' AND matricula=1 AND materia=1`).Scan(&count)
	if count != 1 {
		t.Fatal("item não foi salvo corretamente")
	}
	call("POST", "/integracoes", form, "", "ana")
	_ = a.db.QueryRow(`SELECT count(*) FROM agenda`).Scan(&count)
	if count != 1 {
		t.Fatal("aprovação duplicou item")
	}
	_, err = a.db.Exec(`UPDATE usuarios SET versao=versao+1 WHERE id=1`)
	if err != nil {
		t.Fatal(err)
	}
	if w = call("GET", "/api/agenda", "", "token-ana", ""); w.Code != 401 {
		t.Fatalf("token após alteração de conta: %d", w.Code)
	}
	if _, err = a.listIntegrationTokens(ana); err == nil {
		t.Fatal("versão antiga acessou gestão de chaves")
	}
}
