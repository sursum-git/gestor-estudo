package main

import (
	"database/sql"
	"fmt"
	"net/url"
)

var schoolDays = section{
	Key: "dias", Title: "Dias escolares", New: "Novo dia escolar", Edit: "Editar dia escolar",
	Description: "Registre a frequência, as fotos do caderno e os itens de cada dia.",
	Fields: []field{f("matricula", "Matrícula", "ref*"), f("data", "Dia escolar", "date*"),
		choice("frequencia", "Frequência", "Não informada", "Presente", "Falta", "Falta programada", "Atraso", "Saída antecipada"),
		choice("motivo", "Motivo", "Não se aplica", "Doença", "Consulta médica eletiva", "Viagem", "Motivo familiar", "Outro"),
		f("historico", "Histórico e observações", "textarea")},
	Query: `SELECT d.id,strftime('%d/%m/%Y',d.data),v.descricao,d.frequencia,d.motivo,d.historico,
 (SELECT count(*) FROM agenda WHERE dia_id=d.id),d.matricula
 FROM dias d JOIN vinculos v ON v.id=d.matricula`,
}

const daysSchema = `
CREATE TABLE IF NOT EXISTS dias(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 matricula INTEGER NOT NULL REFERENCES matriculas(id), data TEXT NOT NULL,
 frequencia TEXT NOT NULL DEFAULT 'Não informada', motivo TEXT NOT NULL DEFAULT 'Não se aplica',
 historico TEXT NOT NULL DEFAULT '', UNIQUE(matricula,data), UNIQUE(id,matricula));
`

// A agenda anterior tinha apenas uma data. Ela identifica o dia inicial e continua como prazo.
func migrateDays(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var legacy bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('agenda') WHERE name='id')
 AND NOT EXISTS(SELECT 1 FROM pragma_table_info('agenda') WHERE name='dia_id')`).Scan(&legacy); err != nil {
		return err
	}
	if legacy {
		if _, err = tx.Exec(`ALTER TABLE agenda RENAME TO agenda_antiga; DROP INDEX IF EXISTS agenda_data;`); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(daysSchema + agendaSchema); err != nil {
		return err
	}
	if legacy {
		if _, err = tx.Exec(`INSERT INTO dias(matricula,data) SELECT DISTINCT matricula,data FROM agenda_antiga;
 INSERT INTO agenda(id,dia_id,matricula,materia,tipo,titulo,detalhes,data,hora,estado)
 SELECT i.id,d.id,i.matricula,i.materia,i.tipo,i.titulo,i.detalhes,i.data,i.hora,i.estado
 FROM agenda_antiga i JOIN dias d ON d.matricula=i.matricula AND d.data=i.data;
 DROP TABLE agenda_antiga;`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type schoolDay struct{ ID, Date, Enrollment, Attendance, Reason, Notes, Count, EnrollmentID string }

func (a *app) loadDays(v *view, q url.Values) error {
	var err error
	v.Options["matricula"], err = a.list(refs["matricula"])
	if err != nil {
		return err
	}
	v.Filter = q.Get("matricula")
	date, id := q.Get("data"), q.Get("abrir")
	v.Values["data"] = date
	query := schoolDays.Query + " WHERE (?='' OR d.matricula=?) AND (?='' OR d.data=?) AND (?='' OR d.id=?) ORDER BY d.data DESC,d.id DESC"
	rows, err := a.db.Query(query, v.Filter, v.Filter, date, date, id, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d schoolDay
		if err := rows.Scan(&d.ID, &d.Date, &d.Enrollment, &d.Attendance, &d.Reason, &d.Notes, &d.Count, &d.EnrollmentID); err != nil {
			return err
		}
		v.Days = append(v.Days, d)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if id != "" {
		if len(v.Days) == 0 {
			return sql.ErrNoRows
		}
		v.Day = v.Days[0]
		v.Title = fmt.Sprintf("Dia escolar · %s", v.Day.Date)
		v.Section.Description = v.Day.Enrollment
		return a.loadAgenda(v, url.Values{"dia": {v.Day.ID}})
	}
	return nil
}
