package main

import (
	"database/sql"
	"strings"
)

func adminSection(key string) (section, bool) {
	for _, s := range sections {
		if s.Key == key {
			return s, true
		}
	}
	return section{}, false
}

func (a *app) listAdminRecords(u identity, key string, limited bool) ([]row, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, err
	}
	s, ok := adminSection(key)
	if !ok || s.Query == "" {
		return nil, missingService()
	}
	query := s.Query
	if limited {
		query += " LIMIT 6"
	}
	return a.list(query)
}

func (a *app) getAdminRecord(u identity, key, id string) (map[string]string, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, err
	}
	s, ok := adminSection(key)
	if !ok || id == "" {
		return nil, missingService()
	}
	keys := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		keys = append(keys, f.Key)
	}
	data := make([]sql.NullString, len(keys))
	ptr := make([]any, len(keys))
	for i := range data {
		ptr[i] = &data[i]
	}
	err := a.db.QueryRow("SELECT "+strings.Join(keys, ",")+" FROM "+s.Key+" WHERE id=?", id).Scan(ptr...)
	if err == sql.ErrNoRows {
		return nil, missingService()
	}
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(keys))
	for i, key := range keys {
		values[key] = data[i].String
	}
	return values, nil
}

func (a *app) listAdminReferences(u identity, key, sectionKey, filter string) ([]row, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, err
	}
	query, ok := refs[key]
	if !ok {
		return nil, missingService()
	}
	var args []any
	if key == "materia" && sectionKey == "agenda" {
		query = `SELECT t.id,t.nome || ' — ' || v.descricao,t.matricula FROM materias t JOIN vinculos v ON v.id=t.matricula ORDER BY t.nome`
	}
	if key == "materia" && filter != "" {
		query = `SELECT t.id,t.nome || ' — ' || v.descricao FROM materias t JOIN vinculos v ON v.id=t.matricula WHERE v.id=? ORDER BY t.nome`
		args = append(args, filter)
	}
	return a.list(query, args...)
}

func (a *app) listAdminDayPhotos(u identity, day string) ([]row, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, err
	}
	return a.list(`SELECT id,titulo FROM agenda WHERE dia_id=? AND foto IS NOT NULL ORDER BY id`, day)
}

func (a *app) adminCounts(u identity) (map[string]int, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, s := range sections {
		var n int
		if err := a.db.QueryRow("SELECT count(*) FROM " + s.Key).Scan(&n); err != nil {
			return nil, err
		}
		counts[s.Key] = n
	}
	return counts, nil
}
