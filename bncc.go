package main

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
)

//go:embed bncc-habilidades.json
var bnccData []byte

//go:embed bncc.html
var bnccHTML string
var bnccTemplate = template.Must(template.New("bncc").Parse(bnccHTML))

type bnccItem struct {
	Code       string `json:"codigo"`
	Text       string `json:"texto"`
	Discipline string `json:"disciplina"`
	Stage      string `json:"etapa"`
	Year       string `json:"ano"`
	Source     string `json:"fonte"`
	Kind       string `json:"tipo"`
}

var bnccItems = loadBNCC()

func loadBNCC() []bnccItem {
	var items []bnccItem
	if err := json.Unmarshal(bnccData, &items); err != nil {
		log.Fatal("Base BNCC inválida")
	}
	return items
}
func knownBNCC(code string) bool {
	for _, item := range bnccItems {
		if item.Code == code && item.Kind == "" {
			return true
		}
	}
	return false
}

type bnccView struct {
	Child, Query, Stage, Year, Subject string
	Subjects                           []row
	Items                              []bnccItem
	Total, Page, Previous, Next        int
}

func (a *app) bnccSuggestions(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != http.MethodGet {
		http.Error(w, "Método inválido", http.StatusMethodNotAllowed)
		return
	}
	if err := a.authorizeResponsible(u); err != nil {
		respondServiceError(w, r, err)
		return
	}
	items, err := suggestBNCC(r.URL.Query().Get("busca"))
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(items)
}

func (a *app) bncc(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != http.MethodGet || (u.ID != 0 && u.Role != "Responsável") {
		http.NotFound(w, r)
		return
	}
	v := bnccView{Child: r.URL.Query().Get("filho"), Query: strings.TrimSpace(r.URL.Query().Get("busca")), Stage: r.URL.Query().Get("etapa"), Year: r.URL.Query().Get("ano"), Subject: r.URL.Query().Get("materia")}
	if err := a.authorizeResponsible(u); err != nil {
		respondServiceError(w, r, err)
		return
	}
	if v.Child != "" {
		var err error
		v.Subjects, err = a.bnccSubjects(u, v.Child)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		if v.Subject != "" {
			found := false
			for _, subject := range v.Subjects {
				if subject.ID == v.Subject {
					found = true
					break
				}
			}
			if !found {
				http.NotFound(w, r)
				return
			}
		}
	} else if v.Subject != "" {
		http.NotFound(w, r)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("pagina"))
	result, err := searchBNCC(bnccQuery{Text: v.Query, Stage: v.Stage, Year: v.Year, Page: page})
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Items, v.Total, v.Page, v.Previous, v.Next = result.Items, result.Total, result.Page, result.Previous, result.Next
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = bnccTemplate.Execute(w, v)
}
