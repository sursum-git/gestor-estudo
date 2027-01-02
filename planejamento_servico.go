package main

import (
	"net/mail"
	"strconv"
	"strings"
	"time"
)

func (a *app) applyPlanning(u identity, child string, input commandFields) error {
	action := input.Get("acao")
	if action == "configurar_email" || action == "atraso_tipo" || action == "padrao_tipo" {
		a.alertsMu.Lock()
		defer a.alertsMu.Unlock()
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, child); err != nil {
		return err
	}
	switch action {
	case "configurar_email":
		address := strings.TrimSpace(input.Get("email"))
		delay, e := strconv.Atoi(input.Get("atraso"))
		if e != nil || delay < 1 || delay > 10080 {
			return &serviceError{400, "Prazo para e-mail inválido"}
		}
		if address != "" {
			parsed, e := mail.ParseAddress(address)
			if e != nil || parsed.Address != address || strings.ContainsAny(address, "\r\n") {
				return &serviceError{400, "E-mail inválido"}
			}
		}
		_, err = tx.Exec(`INSERT INTO estudo_config_aviso(usuario,email,atraso_min) VALUES(?,?,?) ON CONFLICT(usuario) DO UPDATE SET email=excluded.email,atraso_min=excluded.atraso_min`, u.ID, address, delay)
	case "atraso_tipo":
		kind := input.Get("tipo")
		delay, e := strconv.Atoi(input.Get("atraso"))
		if !contains(plannedTaskTypes, kind) || e != nil || delay < 1 || delay > 10080 {
			return &serviceError{400, "Confira o tipo e o prazo para e-mail"}
		}
		_, err = tx.Exec(`INSERT INTO estudo_config_tipo(usuario,tipo,atraso_min) VALUES(?,?,?) ON CONFLICT(usuario,tipo) DO UPDATE SET atraso_min=excluded.atraso_min`, u.ID, kind, delay)
	case "padrao_tipo":
		kind := input.Get("tipo")
		if !contains(plannedTaskTypes, kind) {
			return &serviceError{400, "Tipo inválido"}
		}
		_, err = tx.Exec(`DELETE FROM estudo_config_tipo WHERE usuario=? AND tipo=?`, u.ID, kind)
	case "rotina", "excecao":
		total, e1 := strconv.Atoi(input.Get("minutos"))
		other, e2 := strconv.Atoi(input.Get("outras"))
		if e1 != nil || e2 != nil || total < 0 || total > 1440 || other < 0 || other > total {
			return &serviceError{400, "Confira os minutos: outras atividades não podem exceder o total diário."}
		}
		if action == "rotina" {
			day, e := strconv.Atoi(input.Get("semana"))
			if e != nil || day < 0 || day > 6 {
				return &serviceError{400, "Dia inválido"}
			}
			_, err = tx.Exec(`INSERT INTO estudo_rotina(filho,dia,minutos,outras) VALUES(?,?,?,?) ON CONFLICT(filho,dia) DO UPDATE SET minutos=excluded.minutos,outras=excluded.outras`, child, day, total, other)
		} else {
			date := input.Get("data")
			if _, e := time.Parse(time.DateOnly, date); e != nil {
				return &serviceError{400, "Data inválida"}
			}
			_, err = tx.Exec(`INSERT INTO estudo_excecao(filho,data,minutos,outras) VALUES(?,?,?,?) ON CONFLICT(filho,data) DO UPDATE SET minutos=excluded.minutos,outras=excluded.outras`, child, date, total, other)
		}
	case "tarefa":
		id := input.Get("tarefa")
		minutes, e1 := strconv.Atoi(input.Get("minutos"))
		advance, e2 := strconv.Atoi(input.Get("antecedencia"))
		manual := strings.TrimSpace(input.Get("prazo_manual"))
		if e1 != nil || e2 != nil || minutes < 1 || minutes > 10080 || advance < 0 || advance > 365 {
			return &serviceError{400, "Confira a duração e antecedência"}
		}
		if manual != "" {
			if _, e := time.Parse(time.DateOnly, manual); e != nil {
				return &serviceError{400, "Prazo inválido"}
			}
		}
		var allowed bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM agenda i JOIN matriculas m ON m.id=i.matricula WHERE i.id=? AND m.filho=? AND i.tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação') AND i.estado IN ('Pendente','Em andamento'))`, id, child).Scan(&allowed)
		if err == nil && !allowed {
			return missingService()
		}
		if err == nil {
			_, err = tx.Exec(`INSERT INTO estudo_tarefas(agenda,minutos,antecedencia,prazo_manual) VALUES(?,?,?,?) ON CONFLICT(agenda) DO UPDATE SET minutos=excluded.minutos,antecedencia=excluded.antecedencia,prazo_manual=excluded.prazo_manual`, id, minutes, advance, manual)
		}
	case "remover_excecao":
		date := input.Get("data")
		if _, e := time.Parse(time.DateOnly, date); e != nil {
			return &serviceError{400, "Data inválida"}
		}
		_, err = tx.Exec(`DELETE FROM estudo_excecao WHERE filho=? AND data=?`, child, date)
	case "remover_aula_extra":
		subject, date := input.Get("materia"), input.Get("data")
		if _, e := time.Parse(time.DateOnly, date); e != nil {
			return &serviceError{400, "Data inválida"}
		}
		_, err = tx.Exec(`DELETE FROM estudo_aulas_extra WHERE materia=? AND data=? AND EXISTS(SELECT 1 FROM materias t JOIN matriculas m ON m.id=t.matricula WHERE t.id=estudo_aulas_extra.materia AND m.filho=?)`, subject, date, child)
	case "concluir", "reabrir":
		state, previous := "Concluído", "Pendente"
		if action == "reabrir" {
			state, previous = "Pendente", "Concluído"
		}
		result, e := tx.Exec(`UPDATE agenda SET estado=? WHERE id=? AND matricula IN (SELECT id FROM matriculas WHERE filho=?) AND tipo IN ('Estudo ou revisão','Lição de casa','Entrega de trabalho','Prova ou avaliação','Apresentação') AND ((?='Pendente' AND estado IN ('Pendente','Em andamento')) OR estado=?)`, state, input.Get("tarefa"), child, previous, previous)
		err = e
		if err == nil {
			n, e := result.RowsAffected()
			if e != nil {
				err = e
			} else if n == 0 {
				return missingService()
			}
		}
	case "progresso":
		id, date := input.Get("tarefa"), input.Get("data")
		minutes, e := strconv.Atoi(input.Get("minutos"))
		parsed, eDate := time.Parse(time.DateOnly, date)
		now, _, clockErr := referenceNowDB(tx, child, time.Now())
		if clockErr != nil {
			return clockErr
		}
		if e != nil || eDate != nil || minutes < 0 || minutes > 1440 || parsed.Format(time.DateOnly) > now.Format(time.DateOnly) {
			return &serviceError{400, "Confira a data e os minutos estudados"}
		}
		var allowed bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM agenda i JOIN matriculas m ON m.id=i.matricula JOIN estudo_tarefas t ON t.agenda=i.id WHERE i.id=? AND m.filho=?)`, id, child).Scan(&allowed)
		if err == nil && !allowed {
			return missingService()
		}
		if err == nil {
			_, err = tx.Exec(`INSERT INTO estudo_progresso(agenda,data,minutos) VALUES(?,?,?) ON CONFLICT(agenda,data) DO UPDATE SET minutos=excluded.minutos`, id, date, minutes)
		}
	case "aula_extra":
		subject, date := input.Get("materia"), input.Get("data")
		if _, e := time.Parse(time.DateOnly, date); e != nil {
			return &serviceError{400, "Data inválida"}
		}
		var allowed bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM materias t JOIN matriculas m ON m.id=t.matricula WHERE t.id=? AND m.filho=?)`, subject, child).Scan(&allowed)
		if err == nil && !allowed {
			return missingService()
		}
		if err == nil {
			_, err = tx.Exec(`INSERT OR IGNORE INTO estudo_aulas_extra(materia,data) VALUES(?,?)`, subject, date)
		}
	default:
		return &serviceError{400, "Ação inválida"}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
