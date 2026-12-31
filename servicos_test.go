package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"
)

func TestServicosRespeitamAcessoSemTela(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno');
	 INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00');
	 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	command := commandFields{"acao": "rotina", "minutos": "90", "outras": "30", "semana": "2"}
	if err = a.applyPlanning(ana, "1", command); err != nil {
		t.Fatalf("rotina autorizada: %v", err)
	}
	if err = a.applyPlanning(ana, "2", command); err == nil {
		t.Fatal("outra família conseguiu alterar rotina")
	}
	if err = a.applyAcompanhamento(ana, "2", commandFields{"acao": "materia", "nome": "Frações"}); err == nil {
		t.Fatal("outra família conseguiu alterar acompanhamento")
	}
	if _, err = a.bnccSubjects(ana, "2"); err == nil {
		t.Fatal("consulta BNCC acessou matérias de outra criança")
	}
	if _, err = a.loadStudyOverview(ana, "2", "", time.Now()); err == nil {
		t.Fatal("painel acessou dados de outra criança")
	}
	if _, err = a.queryStudyPlan(ana, "2", time.Now()); err == nil {
		t.Fatal("planejamento acessou dados de outra criança")
	}
	if _, err = a.queryReaderPanel(ana, "2", "agenda"); err == nil {
		t.Fatal("consulta acessou agenda de outra criança")
	}
	command["outras"] = "100"
	var invalid *serviceError
	if err = a.applyPlanning(ana, "1", command); !errors.As(err, &invalid) || invalid.code != 400 {
		t.Fatalf("validacao de rotina: %v", err)
	}
	if _, err = a.db.Exec(`UPDATE usuarios SET versao=2 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err = a.applyPlanning(ana, "1", command); err == nil {
		t.Fatal("versão antiga manteve acesso")
	}
	var count int
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_rotina WHERE filho=2`).Scan(&count); err != nil || count != 0 {
		t.Fatal("dados de outra família foram alterados")
	}
}

func TestConsultaBNCCSemTela(t *testing.T) {
	r, err := searchBNCC(bnccQuery{Text: "EF04MA09", Stage: "Ensino Fundamental", Year: "4", Page: 1})
	if err != nil || r.Total != 1 || len(r.Items) != 1 || r.Items[0].Code != "EF04MA09" {
		t.Fatalf("consulta inesperada: %#v %v", r, err)
	}
	if _, err = searchBNCC(bnccQuery{Page: 1001}); err == nil {
		t.Fatal("consulta aceitou página excessiva")
	}
}

func TestServicosAvisosNaoVazamEntreFamilias(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027');
	INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01');
	INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Dever','','2027-02-03','','Pendente');
	INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);
	INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(1,1,1,'teste','Aviso privado','2027-02-01T00:00:00Z');`)
	if err != nil {
		t.Fatal(err)
	}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	if alerts, err := a.listStudyAlerts(bruno); err != nil || len(alerts) != 0 {
		t.Fatal("aviso privado exposto")
	}
	if err = a.markStudyAlertRead(bruno, 1); err == nil {
		t.Fatal("outra família marcou aviso como lido")
	}
	if err = a.markStudyAlertRead(ana, 1); err != nil {
		t.Fatal(err)
	}
}

func TestServicoTurmaIsolaFamilias(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027');
	INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'4','A'),(1,1,'4','B');
	INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'4','A',1,'2027-01-01','Ativa'),(2,1,1,'4','B',2,'2027-01-01','Ativa');
	INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	c := sharedItemCommand{Class: "1", Kind: "Lição de casa", Title: "Exercícios", Date: "2027-02-01"}
	if err = a.saveSharedItem(ana, c); err != nil {
		t.Fatalf("criação autorizada: %v", err)
	}
	if err = a.saveSharedItem(bruno, c); err == nil {
		t.Fatal("outra família publicou na turma")
	}
	if _, err = a.listSharedItems(bruno, "1"); err == nil {
		t.Fatal("outra família consultou turma")
	}
	if items, err := a.listSharedItems(ana, "1"); err != nil || len(items) != 1 {
		t.Fatal("turma autorizada não foi consultada")
	}
	if err = a.applySharedAction(bruno, "1", "confirmar", "1", ""); err == nil {
		t.Fatal("outra família confirmou item")
	}
	if err = a.applySharedAction(ana, "1", "confirmar", "1", ""); err != nil {
		t.Fatal(err)
	}
	if err = a.applySharedAction(ana, "1", "confirmar", "1", ""); err != nil {
		t.Fatal("confirmação repetida deve ser idempotente")
	}
	c.Item = 1
	c.Title = "Alteração"
	if err = a.saveSharedItem(bruno, c); err == nil {
		t.Fatal("outra família editou item")
	}
	if _, err = a.db.Exec(`UPDATE usuarios SET ativo=0 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err = a.saveSharedItem(ana, c); err == nil {
		t.Fatal("conta desativada manteve acesso")
	}
}

func TestServicoContasExigeAdministrador(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if _, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana')`); err != nil {
		t.Fatal(err)
	}
	c := accountCommand{Name: "familia", Role: "Responsável", Active: true, Selected: map[string]bool{"1": true}}
	if err = a.saveAccount(identity{ID: 1, Version: 1, Role: "Responsável"}, c, "senha-segura-123"); err == nil {
		t.Fatal("responsável conseguiu criar conta")
	}
	if err = a.saveAccount(identity{Role: "Administrador"}, c, "curta"); err == nil {
		t.Fatal("aceitou senha curta")
	}
	if err = a.saveAccount(identity{Role: "Administrador"}, c, "senha-segura-123"); err != nil {
		t.Fatalf("cadastro autorizado: %v", err)
	}
	if _, err = a.getAccount(identity{ID: 1, Version: 1, Role: "Responsável"}, "1"); err == nil {
		t.Fatal("responsável consultou conta administrativa")
	}
	if _, _, _, err = a.listAccountOptions(identity{ID: 1, Version: 1, Role: "Responsável"}); err == nil {
		t.Fatal("responsável listou contas")
	}
	if _, err = a.listAdminRecords(identity{ID: 1, Version: 1, Role: "Responsável"}, "filhos", false); err == nil {
		t.Fatal("responsável consultou cadastros administrativos")
	}
	if _, err = a.getAdminRecord(identity{ID: 1, Version: 1, Role: "Responsável"}, "filhos", "1"); err == nil {
		t.Fatal("responsável consultou registro administrativo")
	}
	if _, _, err = a.listAdminDays(identity{ID: 1, Version: 1, Role: "Responsável"}, dayFilter{}); err == nil {
		t.Fatal("responsável consultou dias administrativos")
	}
	if _, err = a.getAdminWeeklySchedule(identity{ID: 1, Version: 1, Role: "Responsável"}, ""); err == nil {
		t.Fatal("responsável consultou grade administrativa")
	}
	if _, _, err = a.listAdminAgenda(identity{ID: 1, Version: 1, Role: "Responsável"}, agendaFilter{}); err == nil {
		t.Fatal("responsável consultou agenda administrativa")
	}
}

func TestServicoFotosValidaAcessoEConteudo(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	if err = a.savePhotos(identity{ID: 1, Role: "Responsável"}, 1, []photo{{data: []byte("inválido")}}); err == nil {
		t.Fatal("responsável acessou serviço administrativo")
	}
	if err = a.savePhotos(identity{Role: "Administrador"}, 1, []photo{{data: []byte("inválido")}}); err == nil {
		t.Fatal("serviço aceitou conteúdo que não é imagem")
	}
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'); INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err = png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err = a.savePhotos(identity{Role: "Administrador"}, 1, []photo{{data: data.Bytes()}}); err != nil {
		t.Fatal(err)
	}
	if _, err = a.getAgendaPhoto(identity{ID: 2, Version: 1, Role: "Responsável"}, "1"); err == nil {
		t.Fatal("outra família acessou foto")
	}
	if _, err = a.getAgendaPhoto(identity{ID: 1, Version: 1, Role: "Responsável"}, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.getAgendaPhoto(identity{ID: 1, Version: 1, Role: "Professor particular"}, "1"); err == nil {
		t.Fatal("professor acessou foto privada")
	}
}
