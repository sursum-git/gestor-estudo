package main

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/mattn/go-sqlite3"
	"log"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

type field struct {
	Key, Label, Kind string
	Required         bool
	Options          []string
}

func f(key, label, kind string) field {
	return field{key, label, strings.TrimSuffix(kind, "*"), strings.HasSuffix(kind, "*"), nil}
}
func choice(key, label string, options ...string) field {
	return field{key, label, "select", true, options}
}

type section struct {
	Key, Title, New, Edit, Description string
	Fields                             []field
	Headers                            []string
	Query                              string
}

var children = section{"filhos", "Filhos", "Cadastrar filho", "Editar filho", "Dados pessoais e observações de cada filho.",
	[]field{f("nome", "Nome completo", "text*"), f("nascimento", "Data de nascimento", "date"), f("notas", "Observações", "textarea")},
	[]string{"Nome", "Nascimento", "Matrículas"},
	"SELECT id,nome,coalesce(strftime('%d/%m/%Y',nascimento),''),(SELECT count(*) FROM matriculas WHERE filho=filhos.id) FROM filhos ORDER BY nome COLLATE NOCASE"}
var schools = section{"escolas", "Escolas", "Cadastrar escola", "Editar escola", "Instituições de ensino, cursos e contatos.",
	[]field{f("nome", "Nome da instituição", "text*"), f("tipo", "Tipo de ensino", "text"), f("telefone", "Telefone", "tel"), f("email", "E-mail", "email"), f("endereco", "Endereço", "text"), f("site", "Site", "url"), f("coordenacao", "Coordenação", "text"), choice("estado", "Situação", "Ativa", "Inativa"), f("notas", "Observações", "textarea")},
	[]string{"Escola", "Tipo", "Telefone", "Situação"}, "SELECT id,nome,tipo,telefone,estado FROM escolas ORDER BY nome COLLATE NOCASE"}

type row struct {
	ID    string
	Cells []string
}
type view struct {
	Login, Form, Deleting bool
	Title, Error, ID      string
	Section               section
	Sections              []section
	Values                map[string]string
	Options               map[string][]row
	Rows                  []row
	Counts                map[string]int
}

func (a *app) list(query string) ([]row, error) {
	rs, err := a.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	var result []row
	for rs.Next() {
		values := make([]string, len(cols))
		dest := make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		if err = rs.Scan(dest...); err != nil {
			return nil, err
		}
		result = append(result, row{values[0], values[1:]})
	}
	return result, rs.Err()
}
func fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "Falha ao acessar os dados.", 500)
}
func (a *app) manage(w http.ResponseWriter, r *http.Request) {
	v := view{Title: "Visão geral", Sections: sections, Values: map[string]string{}, Counts: map[string]int{}, Options: map[string][]row{}}
	if r.URL.Path == "/" && r.Method == "GET" {
		for _, s := range sections {
			var n int
			if err := a.db.QueryRow("SELECT count(*) FROM " + s.Key).Scan(&n); err != nil {
				fail(w, err)
				return
			}
			v.Counts[s.Key] = n
		}
		v.Section = enrollments
		rows, err := a.list(enrollments.Query + " LIMIT 6")
		if err != nil {
			fail(w, err)
			return
		}
		v.Rows = rows
		render(w, v)
		return
	}
	var s section
	for _, item := range sections {
		if r.URL.Path == "/"+item.Key {
			s = item
		}
	}
	if s.Key == "" {
		http.NotFound(w, r)
		return
	}
	v.Section = s
	v.Title = s.Title
	q := r.URL.Query()
	if !q.Has("id") && !q.Has("novo") && r.Method == "GET" {
		rows, err := a.list(s.Query)
		if err != nil {
			fail(w, err)
			return
		}
		v.Rows = rows
		render(w, v)
		return
	}
	v.Form = true
	v.Title = s.New
	keys := []string{}
	for _, field := range s.Fields {
		keys = append(keys, field.Key)
	}
	if q.Has("id") {
		v.ID = q.Get("id")
		v.Title = s.Edit
		data := make([]string, len(keys))
		ptr := make([]any, len(keys))
		for i := range data {
			ptr[i] = &data[i]
		}
		err := a.db.QueryRow("SELECT "+strings.Join(keys, ",")+" FROM "+s.Key+" WHERE id=?", v.ID).Scan(ptr...)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		for i, key := range keys {
			v.Values[key] = data[i]
		}
		v.Deleting = q.Has("excluir")
		if v.Deleting {
			v.Title = "Confirmar exclusão"
		}
	}
	if r.Method == "POST" {
		var err error
		if v.Deleting {
			if r.PostForm.Get("confirmar") != "sim" {
				http.Error(w, "Confirmação necessária", 400)
				return
			}
			_, err = a.db.Exec("DELETE FROM "+s.Key+" WHERE id=?", v.ID)
		} else {
			for _, key := range keys {
				v.Values[key] = strings.TrimSpace(r.PostForm.Get(key))
			}
			v.Error = validate(s, v.Values)
			if v.Error == "" {
				err = a.save(s, keys, v)
			}
		}
		if err != nil {
			var se sqlite3.Error
			if !errors.As(err, &se) || se.Code != sqlite3.ErrConstraint {
				fail(w, err)
				return
			}
			v.Error = "Confira os dados. Já existe um registro igual ou há um vínculo inválido."
			if v.Deleting {
				v.Error = "Este cadastro tem matrículas vinculadas e deve ser preservado."
			}
		}
		if v.Error == "" {
			http.Redirect(w, r, "/"+s.Key, 303)
			return
		}
	}
	for _, field := range s.Fields {
		if field.Kind == "ref" {
			rows, err := a.list(refs[field.Key])
			if err != nil {
				fail(w, err)
				return
			}
			v.Options[field.Key] = rows
		}
	}
	render(w, v)
}

// Identificadores SQL vêm exclusivamente das definições de seção.
func (a *app) save(s section, keys []string, v view) error {
	var args []any
	var assignments []string
	for _, key := range keys {
		args = append(args, v.Values[key])
		assignments = append(assignments, key+"=?")
	}
	query := "INSERT INTO " + s.Key + " (" + strings.Join(keys, ",") + ") VALUES (?" + strings.Repeat(",?", len(keys)-1) + ")"
	if v.ID != "" {
		query = "UPDATE " + s.Key + " SET " + strings.Join(assignments, ",") + " WHERE id=?"
		args = append(args, v.ID)
	}
	_, err := a.db.Exec(query, args...)
	return err
}
func validate(s section, m map[string]string) string {
	for _, field := range s.Fields {
		val := m[field.Key]
		if val == "" && !field.Required {
			continue
		}
		ok := val != "" && len(val) <= 4000
		switch field.Kind {
		case "date":
			_, err := time.Parse(time.DateOnly, val)
			ok = ok && err == nil
		case "email":
			address, err := mail.ParseAddress(val)
			ok = ok && err == nil && address.Address == val
		case "number":
			n, err := strconv.Atoi(val)
			ok = err == nil && n >= 1000 && n <= 9999 && len(val) == 4
		case "select":
			ok = false
			for _, o := range field.Options {
				if o == val {
					ok = true
				}
			}
		}
		if !ok {
			return fmt.Sprintf("Confira o campo “%s”.", field.Label)
		}
	}
	if m["fim"] != "" && m["inicio"] > m["fim"] {
		return "A data final deve ser igual ou posterior à inicial."
	}
	if m["nascimento"] > time.Now().Format(time.DateOnly) {
		return "A data de nascimento não pode estar no futuro."
	}
	return ""
}
