package main

import "database/sql"

// São aceitas somente seções definidas pelo programa; nomes nunca vêm da IA.
func knownSection(key string) bool {
	for _, s := range sections {
		if s.Key == key {
			return true
		}
	}
	return false
}

func (a *app) saveAdministrativeRecord(actor identity, definition section, c *recordCommand) (string, error) {
	if actor.ID != 0 || actor.Role != "Administrador" {
		return "", &serviceError{403, "Sem permissão"}
	}
	if !knownSection(definition.Key) {
		return "", missingService()
	}
	keys := make([]string, 0, len(definition.Fields)+1)
	for _, s := range sections {
		if s.Key == definition.Key {
			if len(s.Fields) != len(definition.Fields) {
				return "", missingService()
			}
			for i, f := range s.Fields {
				if definition.Fields[i].Key != f.Key || definition.Fields[i].Kind != f.Kind || definition.Fields[i].Required != f.Required {
					return "", missingService()
				}
				keys = append(keys, f.Key)
			}
			break
		}
	}
	if msg := validate(definition, c.Values); msg != "" {
		return msg, nil
	}
	if definition.Key == "aulas" || definition.Key == "materias" {
		a.scheduleMu.Lock()
		defer a.scheduleMu.Unlock()
		msg, err := a.checkSchedule(definition.Key, *c)
		if msg != "" || err != nil {
			return msg, err
		}
	}
	var err error
	if definition.Key == "agenda" && c.Values["tipo"] != "Foto da agenda" {
		return saveAgenda(a.db, definition, c)
	}
	if definition.Key == "agenda" {
		var enrollment string
		err = a.db.QueryRow(`SELECT matricula FROM dias WHERE id=?`, c.Values["dia_id"]).Scan(&enrollment)
		if err == sql.ErrNoRows {
			return "Escolha um dia escolar válido.", nil
		}
		if err != nil {
			return "", err
		}
		c.Values["matricula"] = enrollment
		keys = append(keys, "matricula")
	}
	if err = saveRecord(a.db, definition, keys, c); err != nil {
		return "", err
	}
	if definition.Key == "matriculas" {
		err = a.syncEnrollmentClass(c.ID)
	}
	return "", err
}

func (a *app) deleteAdministrativeRecord(actor identity, key, id string, confirmed bool) error {
	if actor.ID != 0 || actor.Role != "Administrador" {
		return &serviceError{403, "Sem permissão"}
	}
	if !knownSection(key) || id == "" {
		return missingService()
	}
	if !confirmed {
		return invalidService("Confirmação necessária")
	}
	_, err := a.db.Exec("DELETE FROM "+key+" WHERE id=?", id)
	return err
}
