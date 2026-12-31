package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCadastroPendenteExigeAprovacaoEVinculo(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-admin-123")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if _, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Beto')`); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"nome": {"Pessoa Teste"}, "email": {"familia@example.com"}, "usuario": {"familia"}, "senha": {"senha-familia-123"}, "confirmacao": {"senha-familia-123"}, "observacao": {"Filho: Ana"}}
	r := httptest.NewRequest("POST", "/cadastro", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Aguarde a aprovação") {
		t.Fatalf("cadastro: %d %s", w.Code, w.Body.String())
	}
	if _, ok := a.authenticate("familia", "senha-familia-123"); ok {
		t.Fatal("conta pendente conseguiu entrar")
	}
	var pending, links int
	if err = a.db.QueryRow(`SELECT count(*) FROM cadastro_solicitacoes WHERE status='Pendente'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("pendente: %d %v", pending, err)
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM acessos`).Scan(&links); err != nil || links != 0 {
		t.Fatalf("conta recebeu vínculos: %d %v", links, err)
	}
	a.sessions["admin-teste"] = session{User: identity{Name: "admin", Role: "Administrador"}, Expires: time.Now().Add(time.Hour)}
	adminRequest := httptest.NewRequest("GET", "/usuarios", nil)
	adminRequest.AddCookie(&http.Cookie{Name: "sessao", Value: "admin-teste"})
	adminPage := httptest.NewRecorder()
	a.routes().ServeHTTP(adminPage, adminRequest)
	if adminPage.Code != 200 || !strings.Contains(adminPage.Body.String(), "Pessoa Teste") || !strings.Contains(adminPage.Body.String(), "Revisar e aprovar") {
		t.Fatalf("solicitação não aparece ao administrador: %d %s", adminPage.Code, adminPage.Body.String())
	}
	admin := identity{Name: "admin", Role: "Administrador"}
	cmd := accountCommand{ID: "1", Name: "familia", Role: "Responsável", Active: true, Selected: map[string]bool{}}
	if err = a.saveAccount(admin, cmd, ""); err == nil {
		t.Fatal("aprovou responsável sem criança")
	}
	cmd.Selected["1"] = true
	if err = a.saveAccount(identity{ID: 1, Role: "Responsável"}, cmd, ""); err == nil {
		t.Fatal("responsável aprovou conta")
	}
	if err = a.saveAccount(admin, cmd, ""); err != nil {
		t.Fatal(err)
	}
	u, ok := a.authenticate("familia", "senha-familia-123")
	if !ok || u.ID != 1 {
		t.Fatal("conta aprovada não entrou")
	}
	if err = a.authorizeChild(u, "1"); err != nil {
		t.Fatalf("criança aprovada inacessível: %v", err)
	}
	if err = a.authorizeChild(u, "2"); err == nil {
		t.Fatal("conta acessou criança de outra família")
	}
	if err = a.db.QueryRow(`SELECT count(*) FROM cadastro_solicitacoes WHERE status='Aprovado'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("aprovação: %d %v", pending, err)
	}
}

func TestTrocaSenhaRevogaSessoesEPersisteAdmin(t *testing.T) {
	path := t.TempDir() + "/db"
	a, err := openApp(path, "senha-admin-antiga")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec(`INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('familia','Responsável',?, ?,1)`, "salt", keyFor("senha-familia-antiga", "salt")); err != nil {
		t.Fatal(err)
	}
	u, ok := a.authenticate("familia", "senha-familia-antiga")
	if !ok {
		t.Fatal("login inicial")
	}
	a.sessions["s1"] = session{User: u, Expires: time.Now().Add(time.Hour)}
	a.sessions["s2"] = session{User: u, Expires: time.Now().Add(time.Hour)}
	if err = a.changeOwnPassword(u, "errada", "senha-familia-nova", "senha-familia-nova"); err == nil {
		t.Fatal("trocou sem senha atual")
	}
	if err = a.changeOwnPassword(u, "senha-familia-antiga", "senha-familia-nova", "diferente"); err == nil {
		t.Fatal("aceitou confirmação incorreta")
	}
	if err = a.changeOwnPassword(u, "senha-familia-antiga", "senha-familia-nova", "senha-familia-nova"); err != nil {
		t.Fatal(err)
	}
	if _, ok = a.authenticate("familia", "senha-familia-antiga"); ok {
		t.Fatal("senha antiga ainda funciona")
	}
	if _, ok = a.authenticate("familia", "senha-familia-nova"); !ok {
		t.Fatal("senha nova não funciona")
	}
	if _, err = a.principalFromSession("s1"); err == nil {
		t.Fatal("sessão antiga permaneceu válida")
	}
	a.sessions["sessao-obsoleta"] = session{User: u, Expires: time.Now().Add(time.Hour)}
	if _, err = a.principalFromSession("sessao-obsoleta"); err == nil {
		t.Fatal("versão antiga da conta foi aceita")
	}
	admin, ok := a.authenticate("admin", "senha-admin-antiga")
	if !ok {
		t.Fatal("admin inicial")
	}
	a.sessions["admin-antigo"] = session{User: admin, Expires: time.Now().Add(time.Hour)}
	if err = a.changeOwnPassword(admin, "senha-admin-antiga", "senha-admin-nova", "senha-admin-nova"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.principalFromSession("admin-antigo"); err == nil {
		t.Fatal("sessão administrativa antiga permaneceu válida")
	}
	a.sessions["admin-obsoleto"] = session{User: admin, Expires: time.Now().Add(time.Hour)}
	if _, err = a.principalFromSession("admin-obsoleto"); err == nil {
		t.Fatal("versão administrativa antiga foi aceita")
	}
	if err = a.db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err = openApp(path, "senha-admin-antiga")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if _, ok = a.authenticate("admin", "senha-admin-antiga"); ok {
		t.Fatal("senha de inicialização voltou a funcionar")
	}
	if _, ok = a.authenticate("admin", "senha-admin-nova"); !ok {
		t.Fatal("senha administrativa não persistiu")
	}
}
