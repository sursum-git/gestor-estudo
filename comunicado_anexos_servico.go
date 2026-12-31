package main

import "database/sql"

// authorizeNoticeEditorDB é usado antes do upload e novamente na transação.
func authorizeNoticeEditorDB(db recordDB, u identity, notice int) error {
	if notice < 1 {
		return missingService()
	}
	ok, err := canReadNoticeDB(db, u, notice)
	if err != nil {
		return err
	}
	if !ok {
		return missingService()
	}
	var author int
	err = db.QueryRow(`SELECT autor FROM comunicados WHERE id=?`, notice).Scan(&author)
	if err == sql.ErrNoRows {
		return missingService()
	}
	if err != nil {
		return err
	}
	if u.ID != 0 && u.ID != author {
		return &serviceError{403, "Sem permissão"}
	}
	return nil
}

func (a *app) getNoticeImage(u identity, id string) (photo, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return photo{}, err
	}
	defer tx.Rollback()
	var notice int
	var p photo
	err = tx.QueryRow(`SELECT comunicado,imagem,mime FROM comunicado_imagens WHERE id=?`, id).Scan(&notice, &p.data, &p.mime)
	if err == sql.ErrNoRows {
		return photo{}, missingService()
	}
	if err != nil {
		return photo{}, err
	}
	ok, err := canReadNoticeDB(tx, u, notice)
	if err != nil {
		return photo{}, err
	}
	if !ok {
		return photo{}, missingService()
	}
	return p, nil
}

func (a *app) saveNoticeImage(u identity, notice int, data []byte) error {
	if err := authorizeNoticeEditorDB(a.db, u, notice); err != nil {
		return err
	}
	p, err := validatePhoto(data)
	if err != nil {
		return invalidService("Imagem inválida")
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeNoticeEditorDB(tx, u, notice); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO comunicado_imagens(comunicado,imagem,mime) VALUES(?,?,?)`, notice, p.data, p.mime); err != nil {
		return err
	}
	return tx.Commit()
}
