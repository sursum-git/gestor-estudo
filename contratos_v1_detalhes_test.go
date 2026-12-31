package main

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestContratosDetalhesPreservamPermissoes(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'),('Carla');
 INSERT INTO escolas(nome) VALUES('Escola A'),('Escola B'); INSERT INTO anos(ano) VALUES('2027');
 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'4','A'),(2,1,'4','B');
 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'4','A',1,'2027-01-01','Ativa'),(2,1,1,'4','A',1,'2027-01-01','Ativa'),(3,2,1,'4','B',2,'2027-01-01','Ativa');
 INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Matemática'),(3,'Matemática');
 INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'),(2,'2027-02-01');
 INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Tarefa A','','2027-02-03','','Pendente'),(2,2,2,'Lição de casa','Tarefa B','','2027-02-03','','Pendente');
 INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'),('carla','Responsável','s',x'00'),('prof','Professor particular','s',x'00');
 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3),(4,1); INSERT INTO turma_professor(usuario,turma) VALUES(4,1);
 INSERT INTO estudo_materias(disciplina,nome) VALUES(1,'Frações'); INSERT INTO estudo_materia_bncc(materia,codigo) VALUES(1,'EF04MA09'),(1,'EF04MA10');
 INSERT INTO estudo_materia_tarefa(materia,tarefa) VALUES(1,1); INSERT INTO estudo_catalogo_materias(turma,turno,disciplina,nome) VALUES(1,'','Matemática','Frações');
 INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(1,1,'2027-02-01','Comum','Texto',1);
 INSERT INTO comunicado_imagens(comunicado,imagem,mime) VALUES(1,x'00','image/png'); INSERT INTO comunicado_revisoes(comunicado,texto,autor) VALUES(1,'Anterior',1); INSERT INTO comunicado_tarefas(comunicado,agenda) VALUES(1,1),(1,2);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		id         int
		name, role string
	}{{1, "ana", "Responsável"}, {2, "bruno", "Responsável"}, {3, "carla", "Responsável"}, {4, "prof", "Professor particular"}, {0, "admin", "Administrador"}} {
		version := 1
		if x.id == 0 {
			version = 0
		}
		a.sessions[x.name] = session{User: identity{ID: x.id, Version: version, Name: x.name, Role: x.role}, Expires: time.Now().Add(time.Hour)}
	}
	ana, _ := a.principalFromSession("ana")
	bruno, _ := a.principalFromSession("bruno")
	carla, _ := a.principalFromSession("carla")
	prof, _ := a.principalFromSession("prof")
	admin, _ := a.principalFromSession("admin")
	s := serviceV1{app: a}
	bncc, err := s.subjectBNCC(ana, 1, 1, pageV1{Limit: 1})
	if err != nil || len(bncc) != 1 {
		t.Fatalf("BNCC: %#v %v", bncc, err)
	}
	next, err := s.subjectBNCC(ana, 1, 1, pageV1{Limit: 1, AfterID: bncc[0].ID})
	if err != nil || len(next) != 1 || next[0].Code == bncc[0].Code {
		t.Fatalf("paginação BNCC: %#v %v", next, err)
	}
	if _, err = s.subjectBNCC(bruno, 1, 1, pageV1{}); err == nil {
		t.Fatal("família acessou BNCC privada")
	}
	if rows, e := s.subjectTasks(ana, 1, 1, pageV1{}); e != nil || len(rows) != 1 || rows[0].Title != "Tarefa A" {
		t.Fatalf("tarefas: %#v %v", rows, e)
	}
	if _, err = s.subjectTasks(prof, 1, 1, pageV1{}); err == nil {
		t.Fatal("professor acessou matéria privada")
	}
	if err = s.setRoutine(ana, routineCommandV1{ChildID: 1, Weekday: 1, Minutes: 120, OtherMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	if rules, e := s.studyRules(ana, 1, "2027-01-01", "2027-12-31"); e != nil || len(rules.Routine) != 1 || rules.Routine[0].OtherMinutes != 60 {
		t.Fatalf("rotina: %#v %v", rules, e)
	}
	if _, e := s.studyRules(bruno, 1, "2027-01-01", "2027-12-31"); e == nil {
		t.Fatal("outra família leu rotina")
	}
	if _, e := s.studyRules(ana, 1, "2027-01-01", "2030-01-01"); e == nil {
		t.Fatal("intervalo ilimitado aceito")
	}
	if _, e := s.reminderSettings(prof); e == nil {
		t.Fatal("professor leu configuração de responsável")
	}
	if rows, e := s.subjectCatalog(bruno, 2, 2, pageV1{}); e != nil || len(rows) != 1 {
		t.Fatalf("catálogo compartilhado: %#v %v", rows, e)
	}
	if rows, e := s.subjectCatalog(carla, 3, 3, pageV1{}); e != nil || len(rows) != 0 {
		t.Fatal("catálogo vazou para outra turma")
	}
	if rows, e := s.noticeImages(bruno, 1, pageV1{}); e != nil || len(rows) != 1 {
		t.Fatalf("imagens: %#v %v", rows, e)
	}
	if notice, e := s.notice(bruno, 1); e != nil || notice.Title != "Comum" {
		t.Fatalf("detalhe do comunicado: %#v %v", notice, e)
	}
	if _, e := s.notice(carla, 1); e == nil {
		t.Fatal("detalhe disponível para outra turma")
	}
	if rows, e := s.noticeRevisions(bruno, 1, pageV1{}); e != nil || len(rows) != 1 || rows[0].Text != "Anterior" {
		t.Fatalf("histórico: %#v %v", rows, e)
	}
	if _, err = s.noticeImages(carla, 1, pageV1{}); err == nil {
		t.Fatal("outra turma acessou comunicado")
	}
	if rows, e := s.noticeTasks(ana, 1, pageV1{}); e != nil || len(rows) != 1 || rows[0].Title != "Tarefa A" {
		t.Fatalf("tarefas privadas: %#v %v", rows, e)
	}
	if rows, e := s.noticeTasks(bruno, 1, pageV1{}); e != nil || len(rows) != 1 || rows[0].Title != "Tarefa B" {
		t.Fatalf("tarefas outra família: %#v %v", rows, e)
	}
	if rows, e := s.noticeTasks(prof, 1, pageV1{}); e != nil || len(rows) != 0 {
		t.Fatalf("professor viu tarefas privadas: %#v %v", rows, e)
	}
	if rows, e := s.noticeTasks(admin, 1, pageV1{}); e != nil || len(rows) != 2 {
		t.Fatalf("administrador: %#v %v", rows, e)
	}
	if _, err = s.account(ana, 2); err == nil {
		t.Fatal("responsável acessou conta de outra família")
	}
	if x, e := s.account(admin, 1); e != nil || len(x.ChildIDs) != 1 || x.ChildIDs[0] != 1 {
		t.Fatalf("conta administrativa: %#v %v", x, e)
	}
	if err = s.saveAccount(ana, accountWriteV1{ID: 2}, true); err == nil {
		t.Fatal("responsável alterou conta")
	}
	if err = s.saveAccount(admin, accountWriteV1{ID: 2}, false); err == nil {
		t.Fatal("alteração sem confirmação")
	}
	if _, err = s.createIntegrationKey(ana, "teste", false); err == nil {
		t.Fatal("chave sem confirmação")
	}
	if _, err = s.decideProposal(ana, 1, true, false); err == nil {
		t.Fatal("proposta sem confirmação")
	}
	if err = s.changePush(prof, pushSubscriptionV1{Action: "remover", Endpoint: "https://fcm.googleapis.com/ficticio"}); err == nil {
		t.Fatal("professor gerenciou notificações")
	}
	if err = s.changePush(ana, pushSubscriptionV1{Action: "remover", Endpoint: "http://127.0.0.1"}); err == nil {
		t.Fatal("endereço inseguro de push aceito")
	}
	h := sha256.Sum256([]byte("token-ficticio"))
	if _, err = a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash) VALUES(1,1,'teste',?)`, h[:]); err != nil {
		t.Fatal(err)
	}
	if keys, e := s.integrationKeys(ana, pageV1{}); e != nil || len(keys) != 1 || keys[0].Name != "teste" {
		t.Fatalf("chaves da conta: %#v %v", keys, e)
	}
	if keys, e := s.integrationKeys(bruno, pageV1{}); e != nil || len(keys) != 0 {
		t.Fatalf("chave de outra conta exposta: %#v %v", keys, e)
	}
	if _, e := s.integrationKeys(ana, pageV1{Limit: 101}); e == nil {
		t.Fatal("limite de chaves ignorado")
	}
	if err = s.revokeIntegrationKey(ana, 1, false); err == nil {
		t.Fatal("revogação sem confirmação")
	}
	token, err := a.principalFromToken("token-ficticio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.proposeAgenda(token, agendaProposalV1{DayID: 2, DisciplineID: 2, Kind: "Lição de casa", Title: "Outra família"}); err == nil {
		t.Fatal("proposta na agenda de outra família")
	}
	if id, e := s.proposeAgenda(token, agendaProposalV1{DayID: 1, DisciplineID: 1, Kind: "Lição de casa", Title: "Proposta de teste"}); e != nil || id < 1 {
		t.Fatalf("proposta autorizada: %d %v", id, e)
	}
	var pending int
	if err = a.db.QueryRow(`SELECT count(*) FROM integracao_propostas WHERE usuario=1 AND situacao='Pendente'`).Scan(&pending); err != nil || pending != 1 {
		t.Fatalf("proposta deve ficar pendente: %d %v", pending, err)
	}
	if _, err = s.integrationKeys(token, pageV1{}); err == nil {
		t.Fatal("token gerenciou chaves")
	}
	if err = s.saveAccount(token, accountWriteV1{ID: 1}, true); err == nil {
		t.Fatal("token gerenciou conta")
	}
	if _, err = s.noticeImages(token, 1, pageV1{}); err == nil {
		t.Fatal("token acessou comunicado")
	}
	if _, err = a.db.Exec(`DELETE FROM acessos WHERE usuario=1 AND filho=1`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.subjectTasks(ana, 1, 1, pageV1{}); err == nil {
		t.Fatal("vínculo revogado aceito")
	}
	if _, err = s.noticeImages(ana, 1, pageV1{}); err == nil {
		t.Fatal("acesso revogado aceito")
	}
}

func TestContratosAcessoConcorrenteAoAlterarVinculo(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2)`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["ana"] = session{User: identity{ID: 1, Version: 1, Name: "ana", Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	p, err := a.principalFromSession("ana")
	if err != nil {
		t.Fatal(err)
	}
	s := serviceV1{app: a}
	errors := make(chan error, 100)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				rows, e := s.children(p, pageV1{})
				if e != nil {
					errors <- e
					continue
				}
				for _, x := range rows {
					if x.ID != 1 {
						errors <- fmt.Errorf("outra família visível: %d", x.ID)
					}
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 20; j++ {
			if _, e := a.db.Exec(`DELETE FROM acessos WHERE usuario=1 AND filho=1`); e != nil {
				errors <- e
			}
			if _, e := a.db.Exec(`INSERT INTO acessos(usuario,filho) VALUES(1,1)`); e != nil {
				errors <- e
			}
		}
	}()
	wg.Wait()
	close(errors)
	for e := range errors {
		t.Error(e)
	}
}
