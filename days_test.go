package main

import (
	"database/sql"
	"testing"
)

func TestMigrateDays(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`
 CREATE TABLE matriculas(id INTEGER PRIMARY KEY);
 CREATE TABLE materias(id INTEGER PRIMARY KEY,matricula INTEGER);
 INSERT INTO matriculas VALUES(1),(2);
 INSERT INTO materias VALUES(1,1);
 CREATE TABLE agenda(id INTEGER PRIMARY KEY,matricula INTEGER,materia INTEGER,tipo TEXT,titulo TEXT,detalhes TEXT,data TEXT,hora TEXT,estado TEXT);
 CREATE INDEX agenda_data ON agenda(data,hora);
 INSERT INTO agenda VALUES
 (3,1,1,'Recado','A','Texto','2026-06-01','','Ciente'),
 (4,1,NULL,'Recado','B','','2026-06-01','','Ciente'),
 (5,2,NULL,'Recado','C','','2026-06-01','','Ciente');`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = migrateDays(db); err != nil {
			t.Fatal(err)
		}
		var count, days int
		err = db.QueryRow(`SELECT count(*),count(DISTINCT d.id) FROM agenda i JOIN dias d ON d.id=i.dia_id
 WHERE i.data=d.data AND i.matricula=d.matricula AND d.frequencia='Não informada'`).Scan(&count, &days)
		if err != nil || count != 3 || days != 2 {
			t.Fatalf("migração: %v, %d itens, %d dias", err, count, days)
		}
	}
	if _, err = db.Exec("DELETE FROM dias"); err == nil {
		t.Fatal("dia com itens foi excluído")
	}
	if _, err = db.Exec("UPDATE agenda SET data='2026-06-12' WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	var date string
	err = db.QueryRow("SELECT d.data FROM dias d JOIN agenda i ON d.id=i.dia_id WHERE i.id=3 AND i.materia=1 AND i.detalhes='Texto'").Scan(&date)
	if err != nil || date != "2026-06-01" {
		t.Fatalf("dia original: %q %v", date, err)
	}
}
