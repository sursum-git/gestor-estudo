package main

import (
	"database/sql"
	"strings"
	"time"
)

func (a *app) applyAcompanhamento(u identity, child string, input commandFields) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeChildDB(tx, u, child); err != nil {
		return err
	}
	name := strings.TrimSpace(input.Get("nome"))
	action := input.Get("acao")
	validDate := func(s string) bool { _, e := time.Parse(time.DateOnly, s); return e == nil }
	switch action {
	case "bimestre":
		start, end := input.Get("inicio"), input.Get("fim")
		if name == "" || len(name) > 120 || !validDate(start) || !validDate(end) || start > end {
			return &serviceError{400, "Confira nome e datas do bimestre"}
		}
		var res sql.Result
		var e error
		if id := input.Get("id"); id != "" {
			res, e = tx.Exec(`UPDATE estudo_bimestres SET nome=?,inicio=?,fim=? WHERE id=? AND matricula=? AND matricula IN (SELECT id FROM matriculas WHERE filho=?)`, name, start, end, id, input.Get("matricula"), child)
		} else {
			res, e = tx.Exec(`INSERT INTO estudo_bimestres(matricula,nome,inicio,fim) SELECT id,?,?,? FROM matriculas WHERE id=? AND filho=?`, name, start, end, input.Get("matricula"), child)
		}
		if e != nil {
			return &serviceError{400, "Bimestre inválido ou já cadastrado"}
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return missingService()
		}
	case "materia":
		if name == "" || len(name) > 200 {
			return &serviceError{400, "Informe a matéria"}
		}
		code := strings.ToUpper(strings.TrimSpace(input.Get("codigo_bncc")))
		if code != "" && !knownBNCC(code) {
			return invalidService("Habilidade não encontrada na biblioteca BNCC")
		}
		res, e := tx.Exec(`INSERT INTO estudo_materias(disciplina,nome) SELECT d.id,? FROM materias d JOIN matriculas m ON m.id=d.matricula WHERE d.id=? AND m.filho=?`, name, input.Get("disciplina"), child)
		if e != nil {
			return &serviceError{400, "Matéria inválida ou já cadastrada"}
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return missingService()
		}
		if code != "" {
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			if _, err = tx.Exec(`INSERT INTO estudo_materia_bncc(materia,codigo) VALUES(?,?)`, id, code); err != nil {
				return err
			}
		}
	case "compartilhar":
		res, e := tx.Exec(`INSERT OR IGNORE INTO estudo_catalogo_materias(turma,turno,disciplina,nome) SELECT m.turma_id,coalesce(m.turno,''),d.nome,t.nome FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE t.id=? AND m.filho=? AND m.turma_id IS NOT NULL AND m.estado='Ativa'`, input.Get("materia"), child)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return &serviceError{400, "A matéria já foi compartilhada ou a matrícula não tem turma vinculada"}
		}
	case "copiar_materia":
		res, e := tx.Exec(`INSERT OR IGNORE INTO estudo_materias(disciplina,nome) SELECT d.id,c.nome FROM estudo_catalogo_materias c JOIN matriculas m ON m.turma_id=c.turma AND coalesce(m.turno,'')=c.turno JOIN materias d ON d.matricula=m.id AND d.nome=c.disciplina COLLATE NOCASE WHERE c.id=? AND d.id=? AND m.filho=? AND m.estado='Ativa'`, input.Get("catalogo"), input.Get("disciplina"), child)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return &serviceError{400, "Matéria já cadastrada ou catálogo incompatível com a disciplina e turma"}
		}
	case "referencia_bncc":
		code := strings.ToUpper(strings.TrimSpace(input.Get("codigo")))
		if len(code) < 6 || len(code) > 20 {
			return &serviceError{400, "Informe o código da habilidade BNCC"}
		}
		for _, c := range code {
			if !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
				return &serviceError{400, "Código BNCC inválido"}
			}
		}
		if !knownBNCC(code) {
			return &serviceError{400, "Habilidade não encontrada na biblioteca BNCC"}
		}
		res, e := tx.Exec(`INSERT OR IGNORE INTO estudo_materia_bncc(materia,codigo) SELECT t.id,? FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE t.id=? AND m.filho=?`, code, input.Get("materia"), child)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return &serviceError{400, "Matéria indisponível ou código já associado"}
		}
	case "situacao":
		state, notes := input.Get("situacao"), strings.TrimSpace(input.Get("observacoes"))
		if len(notes) > 4000 || (state != "Pendente" && state != "Em estudo" && state != "Estudada" && state != "Aprendida" && state != "Revisar") {
			return &serviceError{400, "Situação inválida"}
		}
		today := time.Now().Format(time.DateOnly)
		res, e := tx.Exec(`UPDATE estudo_materias SET situacao=?,observacoes=?, estudado_em=CASE WHEN ? IN ('Estudada','Aprendida') AND estudado_em='' THEN ? ELSE estudado_em END, aprendido_em=CASE WHEN ?='Aprendida' AND aprendido_em='' THEN ? WHEN ?<>'Aprendida' THEN '' ELSE aprendido_em END WHERE id=? AND disciplina IN (SELECT d.id FROM materias d JOIN matriculas m ON m.id=d.matricula WHERE m.filho=?)`, state, notes, state, today, state, today, state, input.Get("materia"), child)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return missingService()
		}
	case "vincular":
		res, e := tx.Exec(`INSERT OR IGNORE INTO estudo_materia_tarefa(materia,tarefa) SELECT t.id,i.id FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula JOIN agenda i ON i.matricula=m.id AND i.materia=d.id WHERE t.id=? AND i.id=? AND m.filho=?`, input.Get("materia"), input.Get("tarefa"), child)
		if e != nil {
			return e
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return &serviceError{400, "Escolha tarefa e matéria da mesma disciplina"}
		}
	default:
		return &serviceError{400, "Ação inválida"}
	}
	return tx.Commit()
}
