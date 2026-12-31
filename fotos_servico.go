package main

import "database/sql"

func (a *app) savePhotos(actor identity, day int, photos []photo) error {
	if actor.ID != 0 || actor.Role != "Administrador" {
		return &serviceError{403, "Sem permissão"}
	}
	if day < 1 || len(photos) == 0 || len(photos) > 8 {
		return invalidService("Quantidade de fotos inválida")
	}
	checked := make([]photo, 0, len(photos))
	total := 0
	for _, p := range photos {
		total += len(p.data)
		if total > 32<<20 {
			return invalidService("Fotos excedem o limite de tamanho")
		}
		valid, err := validatePhoto(p.data)
		if err != nil {
			return invalidService(err.Error())
		}
		checked = append(checked, valid)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var enrollment int
	err = tx.QueryRow(`SELECT matricula FROM dias WHERE id=?`, day).Scan(&enrollment)
	if err == sql.ErrNoRows {
		return missingService()
	}
	if err != nil {
		return err
	}
	for _, p := range checked {
		if _, err = tx.Exec(`INSERT INTO agenda(dia_id,matricula,tipo,titulo,detalhes,data,hora,estado,foto,mime) VALUES(?,?,'Foto da agenda','Foto do caderno','','','','Ciente',?,?)`, day, enrollment, p.data, p.mime); err != nil {
			return err
		}
	}
	return tx.Commit()
}
