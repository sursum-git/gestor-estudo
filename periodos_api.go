package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type periodAPI struct {
	ID           int64   `json:"id,omitempty"`
	ChildID      int64   `json:"crianca_id"`
	EnrollmentID int64   `json:"matricula_id"`
	Name         string  `json:"nome"`
	Start        string  `json:"inicio"`
	End          string  `json:"fim"`
	Disciplines  []int64 `json:"disciplina_ids"`
}

type periodContextAPI struct {
	ChildID      int64  `json:"crianca_id"`
	Child        string `json:"crianca"`
	EnrollmentID int64  `json:"matricula_id"`
	DisciplineID int64  `json:"disciplina_id"`
	Discipline   string `json:"disciplina"`
}

func periodContextDB(db recordDB, u identity) ([]periodContextAPI, error) {
	if err := authorizeIntegrationOwnerDB(db, u); err != nil {
		return nil, err
	}
	rs, err := db.Query(`SELECT f.id,f.nome,m.id,coalesce(d.id,0),coalesce(d.nome,'') FROM matriculas m JOIN filhos f ON f.id=m.filho JOIN acessos x ON x.filho=f.id AND x.usuario=? LEFT JOIN materias d ON d.matricula=m.id ORDER BY f.nome,m.id,d.nome LIMIT 2000`, u.ID)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []periodContextAPI{}
	for rs.Next() {
		var x periodContextAPI
		if err = rs.Scan(&x.ChildID, &x.Child, &x.EnrollmentID, &x.DisciplineID, &x.Discipline); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func listPeriodsDB(db recordDB, u identity, child int64) ([]periodAPI, error) {
	if child < 1 {
		return nil, invalidService("Selecione uma criança")
	}
	if err := authorizeChildDB(db, u, formatID(child)); err != nil {
		return nil, err
	}
	rs, err := db.Query(`SELECT b.id,m.filho,m.id,b.nome,b.inicio,b.fim,coalesce((SELECT group_concat(disciplina,',') FROM estudo_periodo_disciplinas WHERE periodo=b.id),'') FROM estudo_bimestres b JOIN matriculas m ON m.id=b.matricula WHERE m.filho=? ORDER BY b.id LIMIT 1000`, child)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []periodAPI{}
	for rs.Next() {
		var p periodAPI
		var ids string
		if err = rs.Scan(&p.ID, &p.ChildID, &p.EnrollmentID, &p.Name, &p.Start, &p.End, &ids); err != nil {
			return nil, err
		}
		p.Disciplines = []int64{}
		if ids != "" {
			for _, s := range strings.Split(ids, ",") {
				id, e := strconv.ParseInt(s, 10, 64)
				if e != nil {
					return nil, e
				}
				p.Disciplines = append(p.Disciplines, id)
			}
		}
		items = append(items, p)
	}
	return items, rs.Err()
}

func (a *app) periodsAPI(w http.ResponseWriter, r *http.Request) {
	p, err := a.tokenPrincipal(r)
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		apiError(w, 401, "Token inválido ou revogado.")
		return
	}
	if r.URL.Path == "/api/periodos/contexto" && r.Method == "GET" {
		items, err := integrationTransaction(a, p, "periodos.contexto", periodContextDB)
		if err != nil {
			apiServiceError(w, err)
			return
		}
		jsonReply(w, 200, items)
		return
	}
	if r.URL.Path == "/api/periodos" && r.Method == "GET" {
		child, err := strconv.ParseInt(r.URL.Query().Get("crianca_id"), 10, 64)
		if err != nil {
			apiError(w, 400, "Criança inválida.")
			return
		}
		items, err := integrationTransaction(a, p, "periodos.listar", func(db recordDB, u identity) ([]periodAPI, error) { return listPeriodsDB(db, u, child) })
		if err != nil {
			apiServiceError(w, err)
			return
		}
		jsonReply(w, 200, items)
		return
	}
	if r.URL.Path != "/api/periodos" || r.Method != "POST" {
		apiError(w, 405, "Método inválido.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var body periodAPI
	if err = dec.Decode(&body); err != nil {
		apiError(w, 400, "JSON inválido.")
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		apiError(w, 400, "JSON inválido.")
		return
	}
	id, err := integrationTransaction(a, p, "periodos.salvar", func(db recordDB, u identity) (int64, error) {
		return savePeriodDB(db, u, periodCommand{ID: body.ID, ChildID: body.ChildID, EnrollmentID: body.EnrollmentID, Name: body.Name, Start: body.Start, End: body.End, DisciplineIDs: body.Disciplines, ReplaceDisciplines: body.Disciplines != nil})
	})
	if err != nil {
		apiServiceError(w, err)
		return
	}
	status := 200
	if body.ID == 0 {
		status = 201
	}
	jsonReply(w, status, map[string]int64{"id": id})
}
