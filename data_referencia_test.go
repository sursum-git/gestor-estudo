package main

import (
	"strings"
	"testing"
	"time"
)

func TestDataReferenciaGlobalEFamilia(t *testing.T) {
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'),('Bruno'); INSERT INTO escolas(nome) VALUES('Escola'); INSERT INTO anos(ano) VALUES('2026');
INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'4','A','2026-01-01','Ativa'),(2,1,1,'4','A','2026-01-01','Ativa');
INSERT INTO materias(matricula,nome) VALUES(1,'Matemática'),(2,'Ciências'); INSERT INTO dias(matricula,data) VALUES(1,'2026-01-01');
INSERT INTO agenda(matricula,dia_id,materia,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,1,'Lição de casa','Exercício','','2026-03-01','','Pendente');
INSERT INTO usuarios(login,perfil,salt,senha) VALUES('ana','Responsável','s',x'00'),('bruno','Responsável','s',x'00'); INSERT INTO acessos(usuario,filho) VALUES(1,1),(2,2);`)
	if err != nil {
		t.Fatal(err)
	}
	admin := identity{Role: "Administrador"}
	ana := identity{ID: 1, Version: 1, Role: "Responsável"}
	bruno := identity{ID: 2, Version: 1, Role: "Responsável"}
	if err = a.saveFamily(admin, "", "Família Ana", []string{"1"}, []string{"1"}); err != nil {
		t.Fatal(err)
	}
	if err = a.setReferenceDate(admin, "", "2026-02-01"); err != nil {
		t.Fatal(err)
	}
	if err = a.setReferenceDate(ana, "1", "2026-03-04"); err != nil {
		t.Fatal(err)
	}
	if err = a.setReferenceDate(bruno, "1", "2026-04-01"); err == nil {
		t.Fatal("outra família alterou a data")
	}
	if err = a.setReferenceDate(ana, "", "2026-04-01"); err == nil {
		t.Fatal("responsável alterou data geral")
	}
	t1, active, err := a.referenceNow("1")
	if err != nil || !active || t1.Format(time.DateOnly) != "2026-03-04" {
		t.Fatalf("família: %v %v %v", t1, active, err)
	}
	t2, _, err := a.referenceNow("2")
	if err != nil || t2.Format(time.DateOnly) != "2026-02-01" {
		t.Fatalf("geral: %v %v", t2, err)
	}
	if err = a.createStudyAlerts(time.Now()); err != nil {
		t.Fatal(err)
	}
	var overdue int
	if err = a.db.QueryRow(`SELECT count(*) FROM estudo_avisos WHERE usuario=1 AND agenda=1 AND evento LIKE 'atraso:%' AND ativo=1`).Scan(&overdue); err != nil || overdue != 1 {
		t.Fatalf("alerta pela data da família: %d %v", overdue, err)
	}
	if _, err = a.db.Exec(`INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(1,'teste@example.com',1); INSERT INTO aulas(materia,dia,inicio,fim) VALUES(1,'Quinta-feira','09:00','10:00')`); err != nil {
		t.Fatal(err)
	}
	var delivered studyMailContent
	if err = a.pendingStudyMail(time.Now().Add(2*time.Minute), func(_ string, c studyMailContent) error { delivered = c; return nil }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(delivered.NextLesson, "05/03/2026") {
		t.Fatalf("próxima aula no e-mail deve usar a data da família: %+v", delivered)
	}
	if _, err = a.db.Exec(`UPDATE agenda SET estado='Concluído' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	var completed string
	if err = a.db.QueryRow(`SELECT data FROM estudo_conclusoes WHERE tarefa=1`).Scan(&completed); err != nil || completed != "2026-03-04" {
		t.Fatalf("data de conclusão: %s %v", completed, err)
	}
	if err = a.saveFamily(admin, "", "Outra", []string{"1"}, []string{"2"}); err == nil {
		t.Fatal("criança vinculada a duas famílias")
	}
	if err = a.setReferenceDate(ana, "1", ""); err != nil {
		t.Fatal(err)
	}
	t1, _, _ = a.referenceNow("1")
	if t1.Format(time.DateOnly) != "2026-02-01" {
		t.Fatal("não voltou à data geral")
	}
	if err = a.setReferenceDate(admin, "", ""); err != nil {
		t.Fatal(err)
	}
	_, active, err = a.referenceNow("1")
	if err != nil || active {
		t.Fatal("não voltou à data real")
	}
}
