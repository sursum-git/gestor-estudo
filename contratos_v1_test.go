package main

import (
	"crypto/sha256"
	"testing"
	"time"
)

func TestContratosV1IsolamPerfisFamiliasEPaginacao(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-ficticia-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'),('Carla'); INSERT INTO escolas(nome) VALUES('Escola A'),('Escola B'); INSERT INTO anos(ano) VALUES('2027');
	 INSERT INTO turmas(escola,letivo,nivel,nome) VALUES(1,1,'4','A'),(2,1,'4','B');
	 INSERT INTO matriculas(filho,escola,letivo,nivel,turma,turma_id,inicio,estado) VALUES(1,1,1,'4','A',1,'2027-01-01','Ativa'),(2,1,1,'4','A',1,'2027-01-01','Ativa'),(3,2,1,'4','B',2,'2027-01-01','Ativa');
	 INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Matemática'),(3,'Português'); INSERT INTO dias(matricula,data) VALUES(1,'2027-02-01'),(2,'2027-02-01');
	 INSERT INTO professores(nome,telefone,email) VALUES('Professor A','',''); UPDATE materias SET professor=1 WHERE id=1; INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Segunda-feira','09:00','10:00');
	 INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Dever A','','2027-02-03','','Pendente'),(1,1,1,'Recado','Privado A','','','','Pendente'),(2,2,2,'Lição de casa','Dever B','','2027-02-03','','Pendente');
	 INSERT INTO estudo_materias(disciplina,nome,observacoes) VALUES(1,'Frações','observação privada');
	 INSERT INTO estudo_bimestres(matricula,nome,inicio,fim) VALUES(1,'Primeiro','2027-02-01','2027-04-30');
	 INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'),('carla','Responsável','s',x'00'),('prof','Professor particular','s',x'00');
	 INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2),(3,3),(4,1); INSERT INTO turma_professor(usuario,turma) VALUES(4,1);
	 INSERT INTO comunicados(escola,turma,recebido_em,titulo,texto,autor) VALUES(1,1,'2027-02-01','Comum A','Texto A',1),(2,2,'2027-02-01','Comum B','Texto B',3);
	 INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(1,1,1,'teste','Aviso A','2027-02-01T00:00:00Z');
	 INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora) VALUES(1,1,'Lição de casa','Compartilhado A','Matemática','','2027-02-02','');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		name, role string
		id         int
	}{{"ana", "Responsável", 1}, {"bruno", "Responsável", 2}, {"carla", "Responsável", 3}, {"prof", "Professor particular", 4}, {"admin", "Administrador", 0}} {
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
	svc := serviceV1{app: a}
	if _, err = svc.children(nil, pageV1{}); err == nil {
		t.Fatal("principal ausente foi aceito")
	}
	children, err := svc.children(ana, pageV1{})
	if err != nil || len(children) != 1 || children[0].Name != "Ana" {
		t.Fatalf("crianças: %#v %v", children, err)
	}
	if _, err = svc.children(ana, pageV1{Limit: 101}); err == nil {
		t.Fatal("limite excessivo aceito")
	}
	if rows, err := svc.schools(ana, pageV1{}); err != nil || len(rows) != 1 || rows[0].Name != "Escola A" {
		t.Fatalf("escolas: %#v %v", rows, err)
	}
	if _, err = svc.schools(prof, pageV1{}); err == nil {
		t.Fatal("professor consultou cadastro de escola")
	}
	if rows, err := svc.schoolYears(ana, pageV1{}); err != nil || len(rows) != 1 || rows[0].Year != "2027" {
		t.Fatalf("anos: %#v %v", rows, err)
	}
	if rows, err := svc.enrollments(ana, 0, pageV1{}); err != nil || len(rows) != 1 || rows[0].ChildID != 1 {
		t.Fatalf("matrículas: %#v %v", rows, err)
	}
	if _, err = svc.enrollments(prof, 0, pageV1{}); err == nil {
		t.Fatal("professor consultou matrículas")
	}
	if rows, err := svc.teachers(ana, pageV1{}); err != nil || len(rows) != 1 || rows[0].Name != "Professor A" {
		t.Fatalf("professores: %#v %v", rows, err)
	}
	if rows, err := svc.lessons(prof, 0, pageV1{}); err != nil || len(rows) != 1 || rows[0].DisciplineID != 1 {
		t.Fatalf("aulas: %#v %v", rows, err)
	}
	if rows, err := svc.schoolDays(bruno, 0, pageV1{}); err != nil || len(rows) != 1 || rows[0].ChildID != 2 {
		t.Fatalf("dias: %#v %v", rows, err)
	}
	if _, err = svc.schoolDays(prof, 0, pageV1{}); err == nil {
		t.Fatal("professor consultou dias privados")
	}
	if rows, err := svc.classes(bruno, pageV1{}); err != nil || len(rows) != 1 || rows[0].ID != 1 {
		t.Fatalf("turmas: %#v %v", rows, err)
	}
	if _, err = svc.accounts(ana, pageV1{}); err == nil {
		t.Fatal("responsável consultou contas")
	}
	if rows, err := svc.accounts(admin, pageV1{}); err != nil || len(rows) != 4 {
		t.Fatalf("contas: %#v %v", rows, err)
	}
	if rows, err := svc.periods(ana, 1, pageV1{}); err != nil || len(rows) != 1 || rows[0].Name != "Primeiro" {
		t.Fatalf("bimestres: %#v %v", rows, err)
	}
	if _, err = svc.periods(bruno, 1, pageV1{}); err == nil {
		t.Fatal("outra família acessou bimestres")
	}
	if rows, err := svc.alerts(ana, pageV1{}); err != nil || len(rows) != 1 || rows[0].Text != "Aviso A" {
		t.Fatalf("avisos: %#v %v", rows, err)
	}
	if rows, err := svc.alerts(bruno, pageV1{}); err != nil || len(rows) != 0 {
		t.Fatal("outra família acessou aviso")
	}
	page, err := svc.agenda(admin, 0, pageV1{Limit: 1})
	if err != nil || len(page) != 1 || page[0].ID != 1 {
		t.Fatalf("primeira página: %#v %v", page, err)
	}
	next, err := svc.agenda(admin, 0, pageV1{Limit: 1, AfterID: page[0].ID})
	if err != nil || len(next) != 1 || next[0].ID != 2 {
		t.Fatalf("segunda página: %#v %v", next, err)
	}
	items, err := svc.agenda(bruno, 0, pageV1{})
	if err != nil || len(items) != 1 || items[0].Title != "Dever B" {
		t.Fatalf("agenda família: %#v %v", items, err)
	}
	items, err = svc.agenda(prof, 0, pageV1{})
	if err != nil || len(items) != 1 || items[0].Title != "Dever A" {
		t.Fatalf("agenda professor: %#v %v", items, err)
	}
	if _, err = svc.subjects(bruno, 1, pageV1{}); err == nil {
		t.Fatal("outra família acessou observações da matéria")
	}
	if topics, err := svc.subjects(ana, 1, pageV1{}); err != nil || len(topics) != 1 || topics[0].Notes != "observação privada" {
		t.Fatal("matéria autorizada indisponível")
	}
	if err = svc.setRoutine(bruno, routineCommandV1{ChildID: 1, Weekday: 1, Minutes: 60}); err == nil {
		t.Fatal("outra família alterou rotina")
	}
	if err = svc.setRoutine(ana, routineCommandV1{ChildID: 1, Weekday: 1, Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.saveChild(ana, childWriteV1{Name: "Intruso"}); err == nil {
		t.Fatal("responsável alterou cadastro administrativo")
	}
	if id, err := svc.saveChild(admin, childWriteV1{Name: "Aluno fictício"}); err != nil || id < 1 {
		t.Fatalf("cadastro administrativo: %d %v", id, err)
	}
	if _, err = svc.saveAgenda(admin, agendaWriteV1{DayID: 1, DisciplineID: 2, Kind: "Lição de casa", Title: "Disciplina incorreta", State: "Pendente"}); err == nil {
		t.Fatal("aceitou disciplina de outra matrícula")
	}
	if _, err = svc.saveChild(admin, childWriteV1{ID: 999, Name: "Inexistente"}); err == nil {
		t.Fatal("edição de registro inexistente aceita")
	}
	if err = svc.createSubject(bruno, createSubjectV1{ChildID: 1, DisciplineID: 1, Name: "Intruso"}); err == nil {
		t.Fatal("responsável criou matéria para outra família")
	}
	if err = svc.createSubject(ana, createSubjectV1{ChildID: 1, DisciplineID: 1, Name: "Decimais", BNCCCode: "EF04MA10"}); err != nil {
		t.Fatal(err)
	}
	if err = svc.setPeriod(bruno, periodCommandV1{ChildID: 1, EnrollmentID: 1, Name: "Inválido", Start: "2027-05-01", End: "2027-06-30"}); err == nil {
		t.Fatal("outra família alterou bimestre")
	}
	if err = svc.setPeriod(ana, periodCommandV1{ChildID: 1, EnrollmentID: 1, Name: "Segundo", Start: "2027-05-01", End: "2027-06-30"}); err != nil {
		t.Fatal(err)
	}
	if err = svc.saveShared(carla, sharedItemV1{ClassID: 1, Kind: "Lição de casa", Title: "Intruso", Date: "2027-02-03"}); err == nil {
		t.Fatal("outra turma publicou item")
	}
	if err = svc.saveShared(bruno, sharedItemV1{ID: 1, ClassID: 1, Kind: "Lição de casa", Title: "Intruso", Date: "2027-02-03"}); err == nil {
		t.Fatal("outro autor editou item")
	}
	if err = svc.deleteAdminRecord(admin, "filhos", 999, false); err == nil {
		t.Fatal("exclusão sem confirmação aceita")
	}
	if _, err = svc.studyPlan(bruno, 1, time.Now()); err == nil {
		t.Fatal("outra família consultou planejamento")
	}
	if notices, err := svc.notices(bruno, pageV1{}); err != nil || len(notices) != 1 || notices[0].Title != "Comum A" {
		t.Fatalf("comunicados: %#v %v", notices, err)
	}
	if notices, err := svc.notices(carla, pageV1{}); err != nil || len(notices) != 1 || notices[0].Title != "Comum B" {
		t.Fatalf("comunicados outra escola: %#v %v", notices, err)
	}
	if _, err = svc.classAgenda(carla, 1, pageV1{}); err == nil {
		t.Fatal("outra turma acessou agenda compartilhada")
	}
	if shared, err := svc.classAgenda(bruno, 1, pageV1{}); err != nil || len(shared) != 1 || shared[0].Title != "Compartilhado A" {
		t.Fatalf("turma autorizada: %#v %v", shared, err)
	}
	h := sha256.Sum256([]byte("token-ficticio"))
	if _, err = a.db.Exec(`INSERT INTO integracao_tokens(usuario,versao,nome,hash) VALUES(1,1,'teste',?)`, h[:]); err != nil {
		t.Fatal(err)
	}
	token, err := a.principalFromToken("token-ficticio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.children(token, pageV1{}); err == nil {
		t.Fatal("token da agenda acessou dados de outro módulo")
	}
	if items, err = svc.agenda(token, 0, pageV1{}); err != nil || len(items) != 2 {
		t.Fatalf("token não listou agenda autorizada: %#v %v", items, err)
	}
	if _, err = a.db.Exec(`DELETE FROM integracao_tokens WHERE hash=?`, h[:]); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.agenda(token, 0, pageV1{}); err == nil {
		t.Fatal("token revogado acessou a agenda")
	}
}
