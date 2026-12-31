package main

import "strings"

type bnccQuery struct {
	Text, Stage, Year string
	Page              int
}
type bnccResult struct {
	Items                       []bnccItem
	Total, Page, Previous, Next int
}

// A sugestão retorna apenas habilidades, sem dados da criança.
func suggestBNCC(text string) ([]bnccItem, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if len(text) > 200 {
		return nil, invalidService("Busca inválida")
	}
	result := []bnccItem{}
	if len([]rune(text)) < 2 {
		return result, nil
	}
	for _, item := range bnccItems {
		if item.Kind == "" && strings.Contains(strings.ToLower(item.Code+" "+item.Text+" "+item.Discipline), text) {
			result = append(result, item)
			if len(result) == 20 {
				break
			}
		}
	}
	return result, nil
}

func searchBNCC(q bnccQuery) (bnccResult, error) {
	q.Text = strings.TrimSpace(q.Text)
	if len(q.Text) > 200 || len(q.Stage) > 40 || len(q.Year) > 20 {
		return bnccResult{}, invalidService("Filtro inválido")
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Page > 1000 {
		return bnccResult{}, invalidService("Página inválida")
	}
	query := strings.ToLower(q.Text)
	var filtered []bnccItem
	for _, x := range bnccItems {
		if q.Stage != "" && x.Stage != q.Stage {
			continue
		}
		if q.Year != "" {
			found := false
			for _, year := range strings.Split(x.Year, ", ") {
				if year == q.Year {
					found = true
				}
			}
			if x.Stage == "Ensino Médio" && (q.Year == "1" || q.Year == "2" || q.Year == "3") {
				found = true
			}
			if !found {
				continue
			}
		}
		if query != "" && !strings.Contains(strings.ToLower(x.Code+" "+x.Text+" "+x.Discipline), query) {
			continue
		}
		filtered = append(filtered, x)
	}
	result := bnccResult{Page: q.Page, Total: len(filtered)}
	start := (q.Page - 1) * 50
	if start < len(filtered) {
		end := min(start+50, len(filtered))
		result.Items = filtered[start:end]
		if end < len(filtered) {
			result.Next = q.Page + 1
		}
	}
	if q.Page > 1 {
		result.Previous = q.Page - 1
	}
	return result, nil
}

func (a *app) bnccSubjects(u identity, child string) ([]row, error) {
	if err := a.authorizeChild(u, child); err != nil {
		return nil, err
	}
	return a.list(`SELECT t.id,t.nome||' · '||d.nome FROM estudo_materias t JOIN materias d ON d.id=t.disciplina JOIN matriculas m ON m.id=d.matricula WHERE m.filho=? ORDER BY d.nome,t.nome`, child)
}
