package main

import (
	"database/sql"
	"errors"
	"strconv"

	"github.com/mattn/go-sqlite3"
)

type childWriteV1 struct {
	ID                     int64
	Name, BirthDate, Notes string
}
type schoolWriteV1 struct {
	ID                                                                 int64
	Name, Kind, Phone, Email, Address, Site, Coordinator, State, Notes string
}
type schoolYearWriteV1 struct {
	ID                      int64
	Year, Start, End, State string
}
type enrollmentWriteV1 struct {
	ID, ChildID, SchoolID, SchoolYearID            int64
	CourseID                                       *int64
	Level, Class, Shift, Number, Start, End, State string
}
type courseWriteV1 struct {
	ID, SchoolID int64
	Name         string
}
type teacherWriteV1 struct {
	ID                 int64
	Name, Phone, Email string
}
type disciplineWriteV1 struct {
	ID, EnrollmentID, TeacherID int64
	Name                        string
}
type lessonWriteV1 struct {
	ID, DisciplineID    int64
	Weekday, Start, End string
}
type dayWriteV1 struct {
	ID, EnrollmentID                int64
	Date, Attendance, Reason, Notes string
}
type agendaWriteV1 struct {
	ID, DayID, DisciplineID                     int64
	Kind, Title, Details, Deadline, Time, State string
}

func optionalID(id int64) string {
	if id == 0 {
		return ""
	}
	return formatID(id)
}
func (s serviceV1) saveAdminRecord(p *servicePrincipal, key string, id int64, values map[string]string) (int64, error) {
	u, err := p.resolveFor(s.app, "cadastros.salvar")
	if err != nil {
		return 0, err
	}
	if err = s.app.adminOnly(u); err != nil {
		return 0, err
	}
	if id < 0 {
		return 0, invalidService("Identificador inválido")
	}
	if key == "matriculas" && id > 0 {
		if _, provided := values["curso"]; !provided {
			var course sql.NullInt64
			err := s.app.db.QueryRow(`SELECT curso FROM matriculas WHERE id=?`, id).Scan(&course)
			if err == sql.ErrNoRows {
				return 0, missingService()
			}
			if err != nil {
				return 0, err
			}
			if course.Valid {
				values["curso"] = formatID(course.Int64)
			}
		}
	}
	definition, ok := adminSection(key)
	if !ok {
		return 0, missingService()
	}
	c := recordCommand{ID: optionalID(id), Values: values}
	message, err := s.app.saveAdministrativeRecord(u, definition, &c)
	if err != nil {
		var se sqlite3.Error
		if errors.As(err, &se) && se.Code == sqlite3.ErrConstraint {
			return 0, invalidService("Confira os dados e vínculos informados")
		}
		return 0, err
	}
	if message != "" {
		return 0, invalidService(message)
	}
	return strconv.ParseInt(c.ID, 10, 64)
}
func (s serviceV1) saveChild(p *servicePrincipal, c childWriteV1) (int64, error) {
	return s.saveAdminRecord(p, "filhos", c.ID, map[string]string{"nome": c.Name, "nascimento": c.BirthDate, "notas": c.Notes})
}
func (s serviceV1) saveSchool(p *servicePrincipal, c schoolWriteV1) (int64, error) {
	return s.saveAdminRecord(p, "escolas", c.ID, map[string]string{"nome": c.Name, "tipo": c.Kind, "telefone": c.Phone, "email": c.Email, "endereco": c.Address, "site": c.Site, "coordenacao": c.Coordinator, "estado": c.State, "notas": c.Notes})
}
func (s serviceV1) saveSchoolYear(p *servicePrincipal, c schoolYearWriteV1) (int64, error) {
	return s.saveAdminRecord(p, "anos", c.ID, map[string]string{"ano": c.Year, "inicio": c.Start, "fim": c.End, "estado": c.State})
}
func (s serviceV1) saveCourse(p *servicePrincipal, c courseWriteV1) (int64, error) {
	if c.SchoolID < 1 {
		return 0, invalidService("Escola inválida")
	}
	return s.saveAdminRecord(p, "cursos", c.ID, map[string]string{"escola": formatID(c.SchoolID), "nome": c.Name})
}
func (s serviceV1) saveEnrollment(p *servicePrincipal, c enrollmentWriteV1) (int64, error) {
	if c.ChildID < 1 || c.SchoolID < 1 || c.SchoolYearID < 1 {
		return 0, invalidService("Vínculo inválido")
	}
	values := map[string]string{"filho": formatID(c.ChildID), "escola": formatID(c.SchoolID), "letivo": formatID(c.SchoolYearID), "nivel": c.Level, "turma": c.Class, "turno": c.Shift, "numero": c.Number, "inicio": c.Start, "fim": c.End, "estado": c.State}
	if c.CourseID != nil {
		if *c.CourseID < 0 {
			return 0, invalidService("Curso inválido")
		}
		values["curso"] = optionalID(*c.CourseID)
	}
	return s.saveAdminRecord(p, "matriculas", c.ID, values)
}
func (s serviceV1) saveTeacher(p *servicePrincipal, c teacherWriteV1) (int64, error) {
	return s.saveAdminRecord(p, "professores", c.ID, map[string]string{"nome": c.Name, "telefone": c.Phone, "email": c.Email})
}
func (s serviceV1) saveDiscipline(p *servicePrincipal, c disciplineWriteV1) (int64, error) {
	if c.EnrollmentID < 1 || c.TeacherID < 0 {
		return 0, invalidService("Vínculo inválido")
	}
	return s.saveAdminRecord(p, "materias", c.ID, map[string]string{"matricula": formatID(c.EnrollmentID), "nome": c.Name, "professor": optionalID(c.TeacherID)})
}
func (s serviceV1) saveLesson(p *servicePrincipal, c lessonWriteV1) (int64, error) {
	if c.DisciplineID < 1 {
		return 0, invalidService("Disciplina inválida")
	}
	return s.saveAdminRecord(p, "aulas", c.ID, map[string]string{"materia": formatID(c.DisciplineID), "dia": c.Weekday, "inicio": c.Start, "fim": c.End})
}
func (s serviceV1) saveDay(p *servicePrincipal, c dayWriteV1) (int64, error) {
	if c.EnrollmentID < 1 {
		return 0, invalidService("Matrícula inválida")
	}
	return s.saveAdminRecord(p, "dias", c.ID, map[string]string{"matricula": formatID(c.EnrollmentID), "data": c.Date, "frequencia": c.Attendance, "motivo": c.Reason, "historico": c.Notes})
}
func (s serviceV1) saveAgenda(p *servicePrincipal, c agendaWriteV1) (int64, error) {
	if c.DayID < 1 || c.DisciplineID < 0 {
		return 0, invalidService("Dia ou disciplina inválidos")
	}
	return s.saveAdminRecord(p, "agenda", c.ID, map[string]string{"dia_id": formatID(c.DayID), "materia": optionalID(c.DisciplineID), "tipo": c.Kind, "titulo": c.Title, "detalhes": c.Details, "data": c.Deadline, "hora": c.Time, "estado": c.State})
}
func (s serviceV1) deleteAdminRecord(p *servicePrincipal, key string, id int64, confirmed bool) error {
	u, err := p.resolveFor(s.app, "cadastros.excluir")
	if err != nil {
		return err
	}
	if id < 1 {
		return invalidService("Identificador inválido")
	}
	return s.app.deleteAdministrativeRecord(u, key, formatID(id), confirmed)
}
func (s serviceV1) addAgendaPhotos(p *servicePrincipal, dayID int64, images [][]byte) error {
	u, err := p.resolveFor(s.app, "fotos.adicionar")
	if err != nil {
		return err
	}
	if dayID < 1 || dayID > int64(^uint(0)>>1) {
		return invalidService("Dia inválido")
	}
	photos := make([]photo, 0, len(images))
	for _, data := range images {
		photos = append(photos, photo{data: data})
	}
	return s.app.savePhotos(u, int(dayID), photos)
}
