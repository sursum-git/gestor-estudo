package main

import (
	"net/http"
	"strings"
)

type readerView struct {
	User     identity
	Children []row
	Child    string
	Panels   []panel
	Current  panel
}

func (a *app) reader(w http.ResponseWriter, r *http.Request, u identity) {
	if r.Method != "GET" {
		http.Error(w, "Acesso somente para consulta.", 403)
		return
	}
	parent := u.Role == "Responsável"
	if r.URL.Path == "/foto" && parent {
		p, err := a.getAgendaPhoto(u, r.URL.Query().Get("id"))
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", p.mime)
		w.Write(p.data)
		return
	}
	v := readerView{User: u, Panels: readerPanels(parent)}
	key := strings.TrimPrefix(r.URL.Path, "/")
	if key == "" {
		key = "agenda"
	}
	for _, p := range v.Panels {
		if p.Key == key {
			v.Current = p
		}
	}
	if v.Current.Key == "" || r.URL.Query().Has("novo") || r.URL.Query().Has("id") || r.URL.Query().Has("abrir") {
		http.NotFound(w, r)
		return
	}
	var err error
	v.Children, err = a.listAccessibleChildren(u)
	if err != nil {
		fail(w, err)
		return
	}
	v.Child = r.URL.Query().Get("filho")
	if v.Child == "" && len(v.Children) > 0 {
		v.Child = v.Children[0].ID
	}
	if v.Child != "" {
		allowed := false
		for _, child := range v.Children {
			if child.ID == v.Child {
				allowed = true
			}
		}
		if !allowed {
			http.NotFound(w, r)
			return
		}
		v.Current, err = a.queryReaderPanel(u, v.Child, key)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
	}
	render(w, map[string]any{"Title": v.Current.Title, "Reader": v})
}
