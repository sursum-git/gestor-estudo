package main

type agendaFilter struct{ Day, Enrollment, Kind, State string }

func (a *app) listAdminAgenda(u identity, f agendaFilter) (agendaList, []row, error) {
	var list agendaList
	if err := a.adminOnly(u); err != nil {
		return list, nil, err
	}
	options, err := a.list(refs["matricula"])
	if err != nil {
		return list, nil, err
	}
	list = agendaList{Types: append([]string{"Foto da agenda"}, itemTypes...), States: itemStates, Kind: f.Kind, State: f.State}
	rs, err := a.db.Query(agenda.Query, f.Day, f.Day, f.Enrollment, f.Enrollment, f.Kind, f.Kind, f.State, f.State)
	if err != nil {
		return list, nil, err
	}
	defer rs.Close()
	for rs.Next() {
		var i agendaItem
		if err = rs.Scan(&i.ID, &i.Title, &i.Kind, &i.State, &i.Date, &i.Time, &i.Enrollment, &i.Subject, &i.Details, &i.DayID, &i.DayDate, &i.NoticeID); err != nil {
			return list, nil, err
		}
		list.Items = append(list.Items, i)
	}
	return list, options, rs.Err()
}
