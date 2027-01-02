package main

import "database/sql"

func migrateIntegrationScopes(db *sql.DB) error {
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('integracao_tokens') WHERE name='escopo')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE integracao_tokens ADD COLUMN escopo TEXT NOT NULL DEFAULT 'agenda'`)
	return err
}

// Preserva IDs, estado e texto das propostas existentes; nenhuma chave é alterada.
func migrateIntegration(db *sql.DB) error {
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('integracao_propostas') WHERE name='matricula')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`ALTER TABLE integracao_propostas RENAME TO integracao_propostas_antigas;
 CREATE TABLE integracao_propostas(id INTEGER PRIMARY KEY,usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,dia INTEGER REFERENCES dias(id),matricula INTEGER REFERENCES matriculas(id),data_registro TEXT,dados TEXT NOT NULL,situacao TEXT NOT NULL DEFAULT 'Pendente',agenda INTEGER REFERENCES agenda(id),criado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
 INSERT INTO integracao_propostas(id,usuario,dia,matricula,data_registro,dados,situacao,agenda,criado) SELECT p.id,p.usuario,p.dia,d.matricula,d.data,p.dados,p.situacao,p.agenda,p.criado FROM integracao_propostas_antigas p LEFT JOIN dias d ON d.id=p.dia;
 DROP TABLE integracao_propostas_antigas;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
