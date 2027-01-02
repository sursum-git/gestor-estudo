package main

import (
	"database/sql"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
)

type taskDetailView struct {
	ID                                                          int
	Title, Child, Kind, State, Subject, Deadline, Hour, Details string
	Admin                                                       bool
}

var taskDetailTemplate = template.Must(template.New("tarefa").Parse(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Tarefa · Gestor de Estudos</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="planning"><header><h1>{{.Title}}</h1><a href="/">Voltar ao início</a></header><section class="box journal"><p><strong>Criança:</strong> {{.Child}}</p><p><strong>Tipo:</strong> {{.Kind}} · <strong>Situação:</strong> {{.State}}</p>{{if .Subject}}<p><strong>Disciplina:</strong> {{.Subject}}</p>{{end}}{{if .Deadline}}<p><strong>Prazo:</strong> {{.Deadline}}{{if .Hour}} às {{.Hour}}{{end}}</p>{{end}}{{if .Details}}<p><strong>Instruções:</strong> {{.Details}}</p>{{end}}{{if .Admin}}<a href="/agenda?id={{.ID}}">Editar tarefa</a>{{else}}<a href="/agenda">Abrir agenda</a>{{end}}</section></main></body></html>`))

// O mesmo vínculo de criança utilizado pelas consultas da família protege o detalhe.
func (a *app) getTaskDetail(u identity, id int) (taskDetailView, error) {
	var v taskDetailView
	if id < 1 || (u.ID == 0 && u.Role != "Administrador") || (u.ID != 0 && u.Role != "Responsável") {
		return v, missingService()
	}
	if err := a.authorizeKnownUser(u); err != nil {
		return v, err
	}
	err := a.db.QueryRow(`SELECT i.id,i.titulo,f.nome,i.tipo,i.estado,coalesce(t.nome,''),coalesce(strftime('%d/%m/%Y',nullif(i.data,'')),''),i.hora,i.detalhes FROM agenda i JOIN matriculas m ON m.id=i.matricula JOIN filhos f ON f.id=m.filho LEFT JOIN materias t ON t.id=i.materia AND t.matricula=i.matricula WHERE i.id=? AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND x.usuario=? AND u.ativo=1 AND u.perfil='Responsável' AND u.versao=?))`, id, u.ID, u.ID, u.Version).Scan(&v.ID, &v.Title, &v.Child, &v.Kind, &v.State, &v.Subject, &v.Deadline, &v.Hour, &v.Details)
	if errors.Is(err, sql.ErrNoRows) {
		return v, missingService()
	}
	v.Admin = u.ID == 0
	return v, err
}

func (a *app) taskDetail(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != http.MethodGet {
		http.Error(w, "Método inválido", http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	v, err := a.getTaskDetail(u, id)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	if err = taskDetailTemplate.Execute(w, v); err != nil {
		log.Print("Falha ao renderizar tarefa: ", err)
	}
}
