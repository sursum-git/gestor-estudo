package main

import (
	"crypto/sha256"
	"testing"
	"time"
)

func TestPrincipalRevalidaSessaoContaEToken(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	b, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Aluno fictício'); INSERT INTO usuarios(login,perfil,salt,senha) VALUES('pai','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1);`)
	if err != nil {
		t.Fatal(err)
	}
	u := identity{ID: 1, Version: 1, Name: "pai", Role: "Responsável"}
	a.sessions["sessao-ficticia"] = session{User: u, Expires: time.Now().Add(time.Hour)}
	if _, err = a.principalFromSession("inexistente"); err == nil {
		t.Fatal("sessão inexistente aceita")
	}
	p, err := a.principalFromSession("sessao-ficticia")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.resolveFor(a, "planejamento.consultar"); err != nil {
		t.Fatal(err)
	}
	if _, err = p.resolveFor(b, "planejamento.consultar"); err == nil {
		t.Fatal("principal aceito em outra instância")
	}
	if err = a.authorizeChild(identity{}, "1"); err == nil {
		t.Fatal("identidade vazia tratada como administrador")
	}
	if err = a.authorizeChild(identity{ID: 1, Version: 1, Role: "Professor particular"}, "1"); err == nil {
		t.Fatal("perfil incompatível aceito")
	}
	h := sha256.Sum256([]byte("token-ficticio"))
	if _, err = a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash) VALUES(1,1,'fictício',?)`, h[:]); err != nil {
		t.Fatal(err)
	}
	tp, err := a.principalFromToken("token-ficticio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tp.resolveFor(a, "agenda.listar"); err != nil {
		t.Fatal(err)
	}
	if _, err = tp.resolveFor(a, "contas.listar"); err == nil {
		t.Fatal("token da agenda ganhou acesso a contas")
	}
	if _, err = integrationTransaction(a, tp, "agenda.listar", listAPIAgendaDB); err != nil {
		t.Fatal(err)
	}
	if _, err = integrationTransaction(a, tp, "contas.listar", listAPIAgendaDB); err == nil {
		t.Fatal("transação aceitou operação fora do escopo")
	}
	if _, err = a.db.Exec(`DELETE FROM integracao_tokens WHERE hash=?`, h[:]); err != nil {
		t.Fatal(err)
	}
	if _, err = tp.resolveFor(a, "agenda.listar"); err == nil {
		t.Fatal("token revogado permaneceu válido")
	}
	if _, err = integrationTransaction(a, tp, "agenda.listar", listAPIAgendaDB); err == nil {
		t.Fatal("transação aceitou token revogado")
	}
	if _, err = a.db.Exec(`UPDATE usuarios SET versao=versao+1 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = p.resolveFor(a, "planejamento.consultar"); err == nil {
		t.Fatal("sessão anterior à alteração permaneceu válida")
	}
	if _, err = a.principalFromSession("sessao-ficticia"); err == nil {
		t.Fatal("sessão antiga foi reutilizada")
	}
}

func TestPrincipalSessaoAdminPrecisaExistir(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.sessions["admin-ficticio"] = session{User: identity{Role: "Administrador"}, Expires: time.Now().Add(time.Hour)}
	p, err := a.principalFromSession("admin-ficticio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.resolveFor(a, "contas.listar"); err != nil {
		t.Fatal(err)
	}
	delete(a.sessions, "admin-ficticio")
	if _, err = p.resolveFor(a, "contas.listar"); err == nil {
		t.Fatal("sessão encerrada permaneceu válida")
	}
}
