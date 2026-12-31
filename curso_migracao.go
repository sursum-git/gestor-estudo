package main

import "database/sql"

func migrateCourses(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('matriculas') WHERE name='curso')`).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		if _, err = tx.Exec(`ALTER TABLE matriculas ADD COLUMN curso INTEGER REFERENCES cursos(id)`); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`CREATE TRIGGER IF NOT EXISTS curso_matricula_insert BEFORE INSERT ON matriculas WHEN NEW.curso IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cursos WHERE id=NEW.curso AND escola=NEW.escola) BEGIN SELECT RAISE(ABORT,'Curso deve pertencer à escola da matrícula'); END;
 CREATE TRIGGER IF NOT EXISTS curso_matricula_update BEFORE UPDATE OF curso,escola ON matriculas WHEN NEW.curso IS NOT NULL AND NOT EXISTS(SELECT 1 FROM cursos WHERE id=NEW.curso AND escola=NEW.escola) BEGIN SELECT RAISE(ABORT,'Curso deve pertencer à escola da matrícula'); END;
 CREATE TRIGGER IF NOT EXISTS curso_escola_update BEFORE UPDATE OF escola ON cursos WHEN NEW.escola<>OLD.escola AND EXISTS(SELECT 1 FROM matriculas WHERE curso=OLD.id) BEGIN SELECT RAISE(ABORT,'Curso vinculado não pode mudar de escola'); END;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
