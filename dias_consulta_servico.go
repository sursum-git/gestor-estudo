package main

type dayFilter struct{ Enrollment, Date, ID string }

func (a *app) listAdminDays(u identity, f dayFilter) ([]schoolDay, []row, error) {
	if err := a.adminOnly(u); err != nil {
		return nil, nil, err
	}
	options, err := a.list(refs["matricula"])
	if err != nil {
		return nil, nil, err
	}
	query := schoolDays.Query + " WHERE (?='' OR d.matricula=?) AND (?='' OR d.data=?) AND (?='' OR d.id=?) ORDER BY d.data DESC,d.id DESC"
	rs, err := a.db.Query(query, f.Enrollment, f.Enrollment, f.Date, f.Date, f.ID, f.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rs.Close()
	var result []schoolDay
	for rs.Next() {
		var d schoolDay
		if err = rs.Scan(&d.ID, &d.Date, &d.Enrollment, &d.Attendance, &d.Reason, &d.Notes, &d.Count, &d.EnrollmentID); err != nil {
			return nil, nil, err
		}
		result = append(result, d)
	}
	return result, options, rs.Err()
}
