package main

import (
	"crypto/sha256"
	"database/sql"
	"time"
)

// servicePrincipal é criado apenas a partir de uma sessão ou token já validado.
// Os adaptadores de transporte nunca devem preencher esses campos com dados do cliente.
type servicePrincipal struct {
	owner     *app
	sessionID string
	tokenHash [32]byte
	byToken   bool
}

func (a *app) principalFromSession(sessionID string) (*servicePrincipal, error) {
	if sessionID == "" {
		return nil, missingService()
	}
	p := &servicePrincipal{owner: a, sessionID: sessionID}
	if _, err := p.resolve(a); err != nil {
		return nil, err
	}
	return p, nil
}

func (a *app) principalFromToken(token string) (*servicePrincipal, error) {
	if token == "" || len(token) > 128 {
		return nil, missingService()
	}
	p := &servicePrincipal{owner: a, tokenHash: sha256.Sum256([]byte(token)), byToken: true}
	if _, err := p.resolve(a); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *servicePrincipal) resolve(a *app) (identity, error) {
	if a == nil {
		return identity{}, missingService()
	}
	return p.resolveDB(a, a.db)
}

func (p *servicePrincipal) resolveDB(a *app, db recordDB) (identity, error) {
	if p == nil || a == nil || p.owner != a {
		return identity{}, missingService()
	}
	if p.byToken {
		var u identity
		err := db.QueryRow(`SELECT u.id,u.versao,u.login,u.perfil FROM integracao_tokens t JOIN usuarios u ON u.id=t.usuario WHERE t.hash=? AND u.ativo=1 AND u.versao=t.versao AND u.perfil='Responsável'`, p.tokenHash[:]).Scan(&u.ID, &u.Version, &u.Name, &u.Role)
		if err == sql.ErrNoRows {
			return identity{}, missingService()
		}
		if err != nil {
			return identity{}, err
		}
		return u, nil
	}
	if p.sessionID == "" {
		return identity{}, missingService()
	}
	a.mu.Lock()
	session, ok := a.sessions[p.sessionID]
	a.mu.Unlock()
	if !ok || !time.Now().Before(session.Expires) {
		return identity{}, missingService()
	}
	u := session.User
	if err := authorizeKnownUserDB(db, u); err != nil {
		return identity{}, err
	}
	return u, nil
}

// O token atual foi emitido exclusivamente para a API da agenda. Não pode
// ganhar outros poderes automaticamente quando novos adaptadores forem criados.
func (p *servicePrincipal) resolveFor(a *app, operation string) (identity, error) {
	if a == nil {
		return identity{}, missingService()
	}
	return p.resolveForDB(a, a.db, operation)
}

func (p *servicePrincipal) resolveForDB(a *app, db recordDB, operation string) (identity, error) {
	if p == nil {
		return identity{}, missingService()
	}
	u, err := p.resolveDB(a, db)
	if err != nil {
		return identity{}, err
	}
	if p.byToken {
		var scope string
		if err = db.QueryRow(`SELECT escopo FROM integracao_tokens WHERE hash=?`, p.tokenHash[:]).Scan(&scope); err != nil {
			return identity{}, err
		}
		allowed := scope == "agenda" && (operation == "agenda.contexto" || operation == "agenda.listar" || operation == "agenda.propor") || scope == "periodos" && (operation == "periodos.contexto" || operation == "periodos.listar" || operation == "periodos.salvar")
		if !allowed {
			return identity{}, &serviceError{403, "Operação não autorizada para esta integração"}
		}
	}
	return u, nil
}
