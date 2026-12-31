package main

import (
	"crypto/rand"
	"regexp"
	"strconv"
	"strings"
)

type accountCommand struct {
	ID, Name, Role            string
	Active                    bool
	Selected, SelectedClasses map[string]bool
}

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,39}$`)

func (a *app) saveAccount(actor identity, c accountCommand, password string) error {
	if actor.ID != 0 || actor.Role != "Administrador" {
		return &serviceError{403, "Sem permissão"}
	}
	c.Name = strings.ToLower(strings.TrimSpace(c.Name))
	switch {
	case !validName.MatchString(c.Name) || c.Name == "admin":
		return invalidService("Use de 3 a 40 letras sem acentos, números, pontos, hífens ou sublinhados. O nome admin é reservado.")
	case c.Role != "Responsável" && c.Role != "Professor particular":
		return invalidService("Escolha o perfil.")
	case c.Active && c.Role == "Responsável" && len(c.Selected) == 0:
		return invalidService("Selecione pelo menos um filho para ativar o acesso.")
	case c.Active && c.Role == "Professor particular" && len(c.Selected) == 0 && len(c.SelectedClasses) == 0:
		return invalidService("Selecione pelo menos um filho ou uma turma para ativar o acesso.")
	case (c.ID == "" || password != "") && len([]rune(password)) < 12:
		return invalidService("Use uma senha com pelo menos 12 caracteres.")
	}
	var salt string
	var key []byte
	if password != "" {
		salt = rand.Text()
		key = keyFor(password, salt)
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := c.ID
	if id == "" {
		result, e := tx.Exec(`INSERT INTO usuarios(login,perfil,ativo,salt,senha) VALUES(?,?,?,?,?)`, c.Name, c.Role, c.Active, salt, key)
		if e != nil {
			return e
		}
		n, e := result.LastInsertId()
		if e != nil {
			return e
		}
		id = strconv.FormatInt(n, 10)
	} else {
		result, e := tx.Exec(`UPDATE usuarios SET login=?,perfil=?,ativo=?,versao=versao+1,salt=coalesce(nullif(?,''),salt),senha=coalesce(?,senha) WHERE id=?`, c.Name, c.Role, c.Active, salt, key, id)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n == 0 {
			return missingService()
		}
		if _, err = tx.Exec(`DELETE FROM acessos WHERE usuario=?`, id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`DELETE FROM turma_professor WHERE usuario=?`, id); err != nil {
		return err
	}
	for child := range c.Selected {
		if _, err = tx.Exec(`INSERT INTO acessos(usuario,filho) VALUES(?,?)`, id, child); err != nil {
			return err
		}
	}
	if c.Role == "Professor particular" {
		for class := range c.SelectedClasses {
			if _, err = tx.Exec(`INSERT INTO turma_professor(usuario,turma) VALUES(?,?)`, id, class); err != nil {
				return err
			}
		}
	}
	if c.Active {
		if _, err = tx.Exec(`UPDATE cadastro_solicitacoes SET status='Aprovado' WHERE usuario=? AND status='Pendente'`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
