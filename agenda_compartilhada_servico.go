package main

import (
	"database/sql"
	"strings"
)

type sharedItemCommand struct {
	Class, Kind, Title, Subject, Details, Date, Time string
	Item                                             int64
}

func (a *app) authorizeSharedClass(u identity, classID string) error {
	return authorizeSharedClassDB(a.db, u, classID)
}
func authorizeSharedClassDB(db recordDB, u identity, classID string) error {
	classes, err := sharedClassesDB(db, u)
	if err != nil {
		return err
	}
	for _, class := range classes {
		if class.ID == classID {
			return nil
		}
	}
	return missingService()
}

// saveSharedItem pode ser chamado por outra interface sem pular as permissões.
func (a *app) saveSharedItem(u identity, c sharedItemCommand) error {
	if u.ID != 0 && u.Role != "Responsável" && u.Role != "Professor particular" {
		return &serviceError{403, "Acesso somente para consulta."}
	}
	var err error
	c.Kind, c.Title, c.Subject, c.Details, c.Date, c.Time = strings.TrimSpace(c.Kind), strings.TrimSpace(c.Title), strings.TrimSpace(c.Subject), strings.TrimSpace(c.Details), strings.TrimSpace(c.Date), strings.TrimSpace(c.Time)
	if msg := validateSharedItem(c.Kind, c.Title, c.Subject, c.Details, c.Date, c.Time); msg != "" {
		return invalidService(msg)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeSharedClassDB(tx, u, c.Class); err != nil {
		return err
	}
	message := "Novo item: " + c.Title
	if c.Item != 0 {
		var author int
		if err = tx.QueryRow(`SELECT autor FROM agenda_turma WHERE id=? AND turma=?`, c.Item, c.Class).Scan(&author); err == sql.ErrNoRows {
			return missingService()
		} else if err != nil {
			return err
		}
		if u.ID != 0 && author != u.ID {
			return &serviceError{403, "Sem permissão para editar este item."}
		}
		_, err = tx.Exec(`UPDATE agenda_turma SET tipo=?,titulo=?,disciplina=?,detalhes=?,data=?,hora=? WHERE id=? AND turma=?`, c.Kind, c.Title, c.Subject, c.Details, c.Date, c.Time, c.Item, c.Class)
		message = "Item alterado: " + c.Title
	} else {
		_, err = tx.Exec(`INSERT INTO agenda_turma(turma,autor,tipo,titulo,disciplina,detalhes,data,hora) VALUES(?,?,?,?,?,?,?,?)`, c.Class, u.ID, c.Kind, c.Title, c.Subject, c.Details, c.Date, c.Time)
	}
	if err != nil {
		return err
	}
	if err = notifyClass(tx, c.Class, u.ID, message); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) applySharedAction(u identity, classID, action, rawID, detail string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := authorizeSharedClassDB(tx, u, classID); err != nil {
		return err
	}
	item, parseErr := sharedNumber(rawID)
	switch action {
	case "ler":
		if parseErr != nil || u.ID == 0 {
			return missingService()
		}
		_, err := tx.Exec(`UPDATE notificacoes SET lida=1 WHERE id=? AND usuario=? AND turma=?`, item, u.ID, classID)
		if err != nil {
			return err
		}
		return tx.Commit()
	case "sinalizar":
		reason := strings.TrimSpace(detail)
		if parseErr != nil || u.ID == 0 || u.Role != "Responsável" || reason == "" || len(reason) > 4000 {
			return invalidService("Sinalização inválida.")
		}
		res, err := tx.Exec(`INSERT OR IGNORE INTO agenda_turma_sinalizacoes(item,usuario,motivo) SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)`, item, u.ID, reason, item, classID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return missingService()
		}
		return tx.Commit()
	case "resolver":
		if parseErr != nil || u.ID != 0 || u.Role != "Administrador" {
			return &serviceError{403, "Sem permissão."}
		}
		_, err := tx.Exec(`UPDATE agenda_turma_sinalizacoes SET estado='Resolvida',resolvida_por=0 WHERE item=? AND EXISTS (SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)`, item, item, classID)
		if err != nil {
			return err
		}
		return tx.Commit()
	case "confirmar":
		if u.ID == 0 || u.Role != "Responsável" {
			return &serviceError{403, "Acesso somente para consulta."}
		}
		if parseErr != nil {
			return missingService()
		}
		res, err := tx.Exec(`INSERT OR IGNORE INTO agenda_turma_confirmacoes(item,usuario) SELECT ?,? WHERE EXISTS(SELECT 1 FROM agenda_turma WHERE id=? AND turma=?)`, item, u.ID, item, classID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			var exists bool
			err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM agenda_turma_confirmacoes c JOIN agenda_turma i ON i.id=c.item WHERE c.item=? AND c.usuario=? AND i.turma=?)`, item, u.ID, classID).Scan(&exists)
			if err != nil {
				return err
			}
			if !exists {
				return missingService()
			}
		}
		return tx.Commit()
	case "copiar":
		if u.ID == 0 || u.Role != "Responsável" {
			return &serviceError{403, "Acesso somente para consulta."}
		}
		enrollment, e := sharedNumber(detail)
		if parseErr != nil || e != nil {
			return missingService()
		}
		if err := copySharedItemDB(tx, u, classID, item, enrollment); err != nil {
			return missingService()
		}
		return tx.Commit()
	default:
		return invalidService("Ação inválida")
	}
}
