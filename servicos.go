package main

import (
	"database/sql"
	"errors"
	"net/http"
	"net/url"
)

// commandFields é independente da origem dos dados; o adaptador HTTP é apenas
// uma das maneiras de construir um comando para os serviços.
type commandFields map[string]string

func (c commandFields) Get(key string) string { return c[key] }
func commandFromForm(values url.Values) commandFields {
	result := make(commandFields, len(values))
	for key := range values {
		result[key] = values.Get(key)
	}
	return result
}

func sharedCommandFromForm(class string, values url.Values) sharedItemCommand {
	return sharedItemCommand{Class: class, Kind: values.Get("tipo"), Title: values.Get("titulo"), Subject: values.Get("disciplina"), Details: values.Get("detalhes"), Date: values.Get("data"), Time: values.Get("hora")}
}

// serviceError descreve uma falha de negócio sem depender de uma requisição HTTP.
type serviceError struct {
	code    int
	message string
}

func (e *serviceError) Error() string     { return e.message }
func invalidService(message string) error { return &serviceError{400, message} }
func missingService() error               { return &serviceError{404, "Registro não encontrado"} }

// O serviço verifica o acesso novamente, inclusive quando chamado fora das telas.
func (a *app) authorizeChild(u identity, child string) error {
	return authorizeChildDB(a.db, u, child)
}

func authorizeChildDB(db recordDB, u identity, child string) error {
	if child == "" {
		return missingService()
	}
	var ok bool
	var err error
	if u.ID == 0 {
		if u.Role != "Administrador" {
			return missingService()
		}
		err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM filhos WHERE id=?)`, child).Scan(&ok)
	} else {
		if u.Role != "Responsável" {
			return missingService()
		}
		err = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM filhos f JOIN acessos x ON x.filho=f.id JOIN usuarios u ON u.id=x.usuario WHERE f.id=? AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')`, child, u.ID, u.Version).Scan(&ok)
	}
	if err != nil {
		return err
	}
	if !ok {
		return missingService()
	}
	return nil
}

func (a *app) authorizeResponsible(u identity) error {
	return authorizeResponsibleDB(a.db, u)
}
func authorizeResponsibleDB(db recordDB, u identity) error {
	if u.ID == 0 {
		if u.Role == "Administrador" {
			return nil
		}
		return missingService()
	}
	if u.Role != "Responsável" {
		return missingService()
	}
	var valid bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM usuarios WHERE id=? AND versao=? AND ativo=1 AND perfil='Responsável')`, u.ID, u.Version).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return missingService()
	}
	return nil
}

func (a *app) authorizeKnownUser(u identity) error {
	return authorizeKnownUserDB(a.db, u)
}
func authorizeKnownUserDB(db recordDB, u identity) error {
	if u.ID == 0 {
		if u.Role != "Administrador" {
			return missingService()
		}
		var version int
		err := db.QueryRow(`SELECT versao FROM admin_credencial WHERE id=1`).Scan(&version)
		if errors.Is(err, sql.ErrNoRows) && u.Version == 0 {
			return nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && version == u.Version {
			return nil
		}
		return missingService()
	}
	if u.Role != "Responsável" && u.Role != "Professor particular" {
		return missingService()
	}
	var ok bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM usuarios WHERE id=? AND versao=? AND ativo=1 AND perfil=?)`, u.ID, u.Version, u.Role).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return missingService()
	}
	return nil
}

// Somente este adaptador traduz erros de domínio em respostas HTTP.
func respondServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var e *serviceError
	if errors.As(err, &e) {
		if e.code == 404 {
			http.NotFound(w, r)
		} else {
			http.Error(w, e.message, e.code)
		}
		return
	}
	fail(w, err)
}
