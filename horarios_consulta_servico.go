package main

type weeklySchedule struct {
	Options, Rows []row
	Filter        string
	Days          []dayPlan
	SubjectCount  int
}

func (a *app) getAdminWeeklySchedule(u identity, filter string) (weeklySchedule, error) {
	var result weeklySchedule
	if err := a.adminOnly(u); err != nil {
		return result, err
	}
	var err error
	result.Options, err = a.list(refs["matricula"])
	if err != nil {
		return result, err
	}
	for _, o := range result.Options {
		if o.ID == filter {
			result.Filter = filter
		}
	}
	result.Rows, err = a.list(lessons.Query+" WHERE (?='' OR v.id=?) ORDER BY a.inicio='',a.inicio,t.nome", result.Filter, result.Filter)
	if err != nil {
		return result, err
	}
	for _, name := range days {
		day := dayPlan{Name: name}
		for _, r := range result.Rows {
			if r.Cells[1] == name {
				day.Classes = append(day.Classes, r)
			}
		}
		result.Days = append(result.Days, day)
	}
	err = a.db.QueryRow(`SELECT count(*) FROM materias WHERE (?='' OR matricula=?)`, result.Filter, result.Filter).Scan(&result.SubjectCount)
	return result, err
}
