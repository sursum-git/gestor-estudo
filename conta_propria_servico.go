package main

import (
	"crypto/rand"
	"net/mail"
	"strings"
	"time"
)

type registrationCommand struct{ Login, Name, Email, Note, Password string }

// A solicitação cria uma conta inativa sem vínculos; só o administrador pode liberá-la.
func (a *app) registerResponsible(c registrationCommand) error {
	c.Login = strings.ToLower(strings.TrimSpace(c.Login))
	c.Name = strings.TrimSpace(c.Name)
	c.Email = strings.TrimSpace(c.Email)
	c.Note = strings.TrimSpace(c.Note)
	address, err := mail.ParseAddress(c.Email)
	if !validName.MatchString(c.Login) || c.Login == "admin" {
		return invalidService("Informe um usuário válido de 3 a 40 caracteres.")
	}
	if len([]rune(c.Name)) < 2 || len([]rune(c.Name)) > 120 || len([]rune(c.Note)) > 1000 || err != nil || address.Address != c.Email || strings.ContainsAny(c.Email, "\r\n") {
		return invalidService("Confira o nome, o e-mail e as informações fornecidas.")
	}
	if len([]rune(c.Password)) < 12 || len([]rune(c.Password)) > 256 {
		return invalidService("Use uma senha com 12 a 256 caracteres.")
	}
	salt := rand.Text()
	key := keyFor(c.Password, salt)
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO usuarios(login,perfil,ativo,salt,senha) VALUES(?,'Responsável',0,?,?)`, c.Login, salt, key)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO cadastro_solicitacoes(usuario,nome,email,observacao,criado_em) VALUES(?,?,?,?,?)`, id, c.Name, c.Email, c.Note, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *app) changeOwnPassword(u identity, current, next, confirmation string) error {
	if len([]rune(next)) < 12 || len([]rune(next)) > 256 {
		return invalidService("Use uma nova senha com 12 a 256 caracteres.")
	}
	if next != confirmation {
		return invalidService("A confirmação da nova senha não confere.")
	}
	verified, ok := a.authenticate(u.Name, current)
	if !ok || verified.ID != u.ID || verified.Version != u.Version || verified.Role != u.Role {
		return invalidService("Senha atual incorreta.")
	}
	salt := rand.Text()
	key := keyFor(next, salt)
	var result interface{ RowsAffected() (int64, error) }
	var err error
	if u.ID == 0 && u.Role == "Administrador" {
		if u.Version == 0 {
			result, err = a.db.Exec(`INSERT INTO admin_credencial(id,salt,senha,versao) VALUES(1,?,?,1) ON CONFLICT(id) DO NOTHING`, salt, key)
		} else {
			result, err = a.db.Exec(`UPDATE admin_credencial SET salt=?,senha=?,versao=versao+1 WHERE id=1 AND versao=?`, salt, key, u.Version)
		}
	} else {
		result, err = a.db.Exec(`UPDATE usuarios SET salt=?,senha=?,versao=versao+1 WHERE id=? AND versao=? AND ativo=1`, salt, key, u.ID, u.Version)
	}
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return missingService()
	}
	a.mu.Lock()
	for id, s := range a.sessions {
		if s.User.ID == u.ID {
			delete(a.sessions, id)
		}
	}
	a.mu.Unlock()
	return nil
}
