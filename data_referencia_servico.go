package main

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

const referenceDateSchema = `
CREATE TABLE IF NOT EXISTS data_referencia_global(id INTEGER PRIMARY KEY CHECK(id=1), deslocamento INTEGER);
INSERT OR IGNORE INTO data_referencia_global(id,deslocamento) VALUES(1,NULL);
CREATE TABLE IF NOT EXISTS familias(id INTEGER PRIMARY KEY, nome TEXT NOT NULL UNIQUE, deslocamento INTEGER);
CREATE TABLE IF NOT EXISTS familia_responsaveis(familia INTEGER NOT NULL REFERENCES familias(id) ON DELETE CASCADE, usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, PRIMARY KEY(familia,usuario));
CREATE TABLE IF NOT EXISTS familia_criancas(familia INTEGER NOT NULL REFERENCES familias(id) ON DELETE CASCADE, filho INTEGER NOT NULL UNIQUE REFERENCES filhos(id) ON DELETE CASCADE, PRIMARY KEY(familia,filho));`

// Os eventos de estudo usam a data da criança; auditoria e segurança usam a hora real.
const referenceDateTriggers = `
DROP TRIGGER IF EXISTS estudo_registra_materia;
CREATE TRIGGER estudo_registra_materia AFTER UPDATE OF situacao ON estudo_materias WHEN NEW.situacao<>OLD.situacao AND NEW.situacao IN ('Em estudo','Estudada','Aprendida') BEGIN INSERT OR IGNORE INTO estudo_materia_eventos(materia,situacao,data) VALUES(NEW.id,NEW.situacao,date('now','localtime',printf('%+d days',coalesce((SELECT f.deslocamento FROM materias d JOIN matriculas m ON m.id=d.matricula JOIN familia_criancas fc ON fc.filho=m.filho JOIN familias f ON f.id=fc.familia WHERE d.id=NEW.disciplina),(SELECT deslocamento FROM data_referencia_global WHERE id=1),0)))); END;
DROP TRIGGER IF EXISTS estudo_registra_conclusao;
CREATE TRIGGER estudo_registra_conclusao AFTER UPDATE OF estado ON agenda WHEN NEW.estado='Concluído' AND OLD.estado<>'Concluído' BEGIN INSERT INTO estudo_conclusoes(tarefa,data) VALUES(NEW.id,date('now','localtime',printf('%+d days',coalesce((SELECT f.deslocamento FROM matriculas m JOIN familia_criancas fc ON fc.filho=m.filho JOIN familias f ON f.id=fc.familia WHERE m.id=NEW.matricula),(SELECT deslocamento FROM data_referencia_global WHERE id=1),0)))); END;
DROP TRIGGER IF EXISTS estudo_registra_conclusao_nova;
CREATE TRIGGER estudo_registra_conclusao_nova AFTER INSERT ON agenda WHEN NEW.estado='Concluído' BEGIN INSERT INTO estudo_conclusoes(tarefa,data) VALUES(NEW.id,date('now','localtime',printf('%+d days',coalesce((SELECT f.deslocamento FROM matriculas m JOIN familia_criancas fc ON fc.filho=m.filho JOIN familias f ON f.id=fc.familia WHERE m.id=NEW.matricula),(SELECT deslocamento FROM data_referencia_global WHERE id=1),0)))); END;`

func migrateReferenceDate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(referenceDateSchema + referenceDateTriggers); err != nil {
		return err
	}
	return tx.Commit()
}

func referenceNowDB(db recordDB, child string, real time.Time) (time.Time, bool, error) {
	var offset sql.NullInt64
	err := db.QueryRow(`SELECT coalesce((SELECT f.deslocamento FROM familias f JOIN familia_criancas fc ON fc.familia=f.id WHERE fc.filho=?),(SELECT deslocamento FROM data_referencia_global WHERE id=1))`, child).Scan(&offset)
	if err != nil {
		return time.Time{}, false, err
	}
	if !offset.Valid {
		return real, false, nil
	}
	return real.AddDate(0, 0, int(offset.Int64)), true, nil
}

func (a *app) referenceNow(child string) (time.Time, bool, error) {
	return referenceNowDB(a.db, child, time.Now())
}

func dateOffset(date string, now time.Time) (*int, error) {
	if date == "" {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, date)
	if err != nil || d.Format(time.DateOnly) != date || d.Year() < 1900 || d.Year() > 2200 {
		return nil, invalidService("Informe uma data válida")
	}
	today, err := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	days := int(d.Sub(today).Hours() / 24)
	return &days, nil
}

func (a *app) setReferenceDate(u identity, family string, date string) error {
	a.referenceMu.Lock()
	defer a.referenceMu.Unlock()
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	offset, err := dateOffset(date, time.Now())
	if err != nil {
		return err
	}
	var value any
	if offset != nil {
		value = *offset
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeKnownUserDB(tx, u); err != nil {
		return err
	}
	if family == "" {
		if u.ID != 0 {
			return missingService()
		}
		if _, err = tx.Exec(`UPDATE data_referencia_global SET deslocamento=? WHERE id=1`, value); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE estudo_avisos SET ativo=0 WHERE lido_em='' AND NOT EXISTS(SELECT 1 FROM familia_criancas fc JOIN familias f ON f.id=fc.familia WHERE fc.filho=estudo_avisos.filho AND f.deslocamento IS NOT NULL)`); err != nil {
			return err
		}
		return tx.Commit()
	}
	id, e := strconv.ParseInt(family, 10, 64)
	if e != nil || id < 1 {
		return invalidService("Família inválida")
	}
	res, err := tx.Exec(`UPDATE familias SET deslocamento=? WHERE id=? AND (?=0 OR EXISTS(SELECT 1 FROM familia_responsaveis fr JOIN usuarios u ON u.id=fr.usuario WHERE fr.familia=familias.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável'))`, value, id, u.ID, u.ID, u.Version)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return missingService()
	}
	if _, err = tx.Exec(`UPDATE estudo_avisos SET ativo=0 WHERE lido_em='' AND filho IN (SELECT filho FROM familia_criancas WHERE familia=?)`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) saveFamily(u identity, id, name string, children, members []string) error {
	a.referenceMu.Lock()
	defer a.referenceMu.Unlock()
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	if u.ID != 0 {
		return missingService()
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 || len(children) > 200 || len(members) > 200 {
		return invalidService("Confira os dados da família")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeKnownUserDB(tx, u); err != nil {
		return err
	}
	var fid int64
	if id == "" {
		result, e := tx.Exec(`INSERT INTO familias(nome) VALUES(?)`, name)
		if e != nil {
			return invalidService("Nome de família inválido ou já cadastrado")
		}
		fid, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		fid, err = strconv.ParseInt(id, 10, 64)
		if err != nil || fid < 1 {
			return invalidService("Família inválida")
		}
		res, e := tx.Exec(`UPDATE familias SET nome=? WHERE id=?`, name, fid)
		if e != nil {
			return invalidService("Nome de família inválido ou já cadastrado")
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return missingService()
		}
		if _, err = tx.Exec(`UPDATE estudo_avisos SET ativo=0 WHERE lido_em='' AND filho IN (SELECT filho FROM familia_criancas WHERE familia=?)`, fid); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM familia_criancas WHERE familia=?`, fid); err != nil {
			return err
		}
		if _, err = tx.Exec(`DELETE FROM familia_responsaveis WHERE familia=?`, fid); err != nil {
			return err
		}
	}
	for _, c := range children {
		n, e := strconv.ParseInt(c, 10, 64)
		if e != nil || n < 1 {
			return invalidService("Criança inválida")
		}
		if _, e = tx.Exec(`INSERT INTO familia_criancas(familia,filho) VALUES(?,?)`, fid, n); e != nil {
			return invalidService("Criança inválida ou já vinculada a outra família")
		}
		if _, e = tx.Exec(`UPDATE estudo_avisos SET ativo=0 WHERE lido_em='' AND filho=?`, n); e != nil {
			return e
		}
	}
	for _, m := range members {
		n, e := strconv.ParseInt(m, 10, 64)
		if e != nil || n < 1 {
			return invalidService("Responsável inválido")
		}
		res, e := tx.Exec(`INSERT INTO familia_responsaveis(familia,usuario) SELECT ?,id FROM usuarios WHERE id=? AND perfil='Responsável' AND ativo=1`, fid, n)
		if e != nil {
			return invalidService("Responsável inválido ou repetido")
		}
		count, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if count != 1 {
			return invalidService("Responsável inválido")
		}
	}
	return tx.Commit()
}
