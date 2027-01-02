package main

import (
	"database/sql"
	"strconv"
	"strings"
)

type schoolV1 struct {
	ID                                                                 int64
	Name, Kind, Phone, Email, Address, Site, Coordinator, State, Notes string
}
type schoolYearV1 struct {
	ID                      int64
	Year, Start, End, State string
}
type enrollmentV1 struct {
	ID, ChildID, SchoolID, SchoolYearID            int64
	ClassID, CourseID                              *int64
	Level, Class, Shift, Number, Start, End, State string
}
type courseV1 struct {
	ID, SchoolID int64
	Name         string
}
type teacherV1 struct {
	ID                 int64
	Name, Phone, Email string
}
type lessonV1 struct {
	ID, DisciplineID, ChildID int64
	Weekday, Start, End       string
}
type schoolDayV1 struct {
	ID, EnrollmentID, ChildID       int64
	Date, Attendance, Reason, Notes string
}
type classV1 struct {
	ID, SchoolID, SchoolYearID int64
	Level, Name                string
}
type accountV1 struct {
	ID          int64
	Login, Role string
	Active      bool
}
type periodV1 struct {
	ID, EnrollmentID, ChildID int64
	Name, Start, End          string
	DisciplineIDs             []int64
}
type alertV1 struct {
	ID, ChildID int64
	Text        string
}
type photoV1 struct {
	MIME string
	Data []byte
}

func (s serviceV1) schools(p *servicePrincipal, page pageV1) ([]schoolV1, error) {
	u, err := p.resolveFor(s.app, "escolas.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT e.id,e.nome,coalesce(e.tipo,''),coalesce(e.telefone,''),coalesce(e.email,''),coalesce(e.endereco,''),coalesce(e.site,''),coalesce(e.coordenacao,''),coalesce(e.estado,''),coalesce(e.notas,'') FROM escolas e WHERE e.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.escola=e.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY e.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []schoolV1{}
	for rs.Next() {
		var x schoolV1
		if err = rs.Scan(&x.ID, &x.Name, &x.Kind, &x.Phone, &x.Email, &x.Address, &x.Site, &x.Coordinator, &x.State, &x.Notes); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) schoolYears(p *servicePrincipal, page pageV1) ([]schoolYearV1, error) {
	u, err := p.resolveFor(s.app, "anos.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT y.id,y.ano,coalesce(y.inicio,''),coalesce(y.fim,''),coalesce(y.estado,'') FROM anos y WHERE y.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.letivo=y.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY y.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []schoolYearV1{}
	for rs.Next() {
		var x schoolYearV1
		if err = rs.Scan(&x.ID, &x.Year, &x.Start, &x.End, &x.State); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) enrollments(p *servicePrincipal, childID int64, page pageV1) ([]enrollmentV1, error) {
	u, err := p.resolveFor(s.app, "matriculas.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 0 {
		return nil, invalidService("Criança inválida")
	}
	rs, err := s.app.db.Query(`SELECT m.id,m.filho,m.escola,m.letivo,m.turma_id,m.curso,coalesce(m.nivel,''),coalesce(m.turma,''),coalesce(m.turno,''),coalesce(m.numero,''),coalesce(m.inicio,''),coalesce(m.fim,''),coalesce(m.estado,'') FROM matriculas m WHERE m.id>? AND (?=0 OR m.filho=?) AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY m.id LIMIT ?`, page.AfterID, childID, childID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []enrollmentV1{}
	for rs.Next() {
		var x enrollmentV1
		var class, course sql.NullInt64
		if err = rs.Scan(&x.ID, &x.ChildID, &x.SchoolID, &x.SchoolYearID, &class, &course, &x.Level, &x.Class, &x.Shift, &x.Number, &x.Start, &x.End, &x.State); err != nil {
			return nil, err
		}
		if class.Valid {
			id := class.Int64
			x.ClassID = &id
		}
		if course.Valid {
			id := course.Int64
			x.CourseID = &id
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) courses(p *servicePrincipal, page pageV1) ([]courseV1, error) {
	u, err := p.resolveFor(s.app, "cursos.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rows, err := s.app.db.Query(`SELECT c.id,c.escola,c.nome FROM cursos c WHERE c.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.curso=c.id AND m.escola=c.escola AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY c.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []courseV1{}
	for rows.Next() {
		var x courseV1
		if err = rows.Scan(&x.ID, &x.SchoolID, &x.Name); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s serviceV1) teachers(p *servicePrincipal, page pageV1) ([]teacherV1, error) {
	u, err := p.resolveFor(s.app, "professores.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT t.id,t.nome,t.telefone,t.email FROM professores t WHERE t.id>? AND (?=0 OR EXISTS(SELECT 1 FROM materias d JOIN matriculas m ON m.id=d.matricula JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE d.professor=t.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY t.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []teacherV1{}
	for rs.Next() {
		var x teacherV1
		if err = rs.Scan(&x.ID, &x.Name, &x.Phone, &x.Email); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) lessons(p *servicePrincipal, childID int64, page pageV1) ([]lessonV1, error) {
	u, err := p.resolveFor(s.app, "aulas.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 0 {
		return nil, invalidService("Criança inválida")
	}
	rs, err := s.app.db.Query(`SELECT a.id,a.materia,m.filho,a.dia,a.inicio,a.fim FROM aulas a JOIN materias d ON d.id=a.materia JOIN matriculas m ON m.id=d.matricula WHERE a.id>? AND (?=0 OR m.filho=?) AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil=?)) ORDER BY a.id LIMIT ?`, page.AfterID, childID, childID, u.ID, u.ID, u.Version, u.Role, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []lessonV1{}
	for rs.Next() {
		var x lessonV1
		if err = rs.Scan(&x.ID, &x.DisciplineID, &x.ChildID, &x.Weekday, &x.Start, &x.End); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) schoolDays(p *servicePrincipal, childID int64, page pageV1) ([]schoolDayV1, error) {
	u, err := p.resolveFor(s.app, "dias.listar")
	if err != nil {
		return nil, err
	}
	if u.Role == "Professor particular" {
		return nil, missingService()
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 0 {
		return nil, invalidService("Criança inválida")
	}
	rs, err := s.app.db.Query(`SELECT d.id,m.id,m.filho,d.data,d.frequencia,d.motivo,d.historico FROM dias d JOIN matriculas m ON m.id=d.matricula WHERE d.id>? AND (?=0 OR m.filho=?) AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY d.id LIMIT ?`, page.AfterID, childID, childID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []schoolDayV1{}
	for rs.Next() {
		var x schoolDayV1
		if err = rs.Scan(&x.ID, &x.EnrollmentID, &x.ChildID, &x.Date, &x.Attendance, &x.Reason, &x.Notes); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) classes(p *servicePrincipal, page pageV1) ([]classV1, error) {
	u, err := p.resolveFor(s.app, "turmas.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT t.id,t.escola,t.letivo,t.nivel,t.nome FROM turmas t WHERE t.id>? AND (?=0 OR EXISTS(SELECT 1 FROM matriculas m JOIN acessos x ON x.filho=m.filho JOIN usuarios u ON u.id=x.usuario WHERE m.turma_id=t.id AND m.estado='Ativa' AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável') OR EXISTS(SELECT 1 FROM turma_professor tp JOIN usuarios u ON u.id=tp.usuario WHERE tp.turma=t.id AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Professor particular')) ORDER BY t.id LIMIT ?`, page.AfterID, u.ID, u.ID, u.Version, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []classV1{}
	for rs.Next() {
		var x classV1
		if err = rs.Scan(&x.ID, &x.SchoolID, &x.SchoolYearID, &x.Level, &x.Name); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) accounts(p *servicePrincipal, page pageV1) ([]accountV1, error) {
	u, err := p.resolveFor(s.app, "contas.listar")
	if err != nil {
		return nil, err
	}
	if err = s.app.adminOnly(u); err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT id,login,perfil,ativo FROM usuarios WHERE id>? ORDER BY id LIMIT ?`, page.AfterID, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []accountV1{}
	for rs.Next() {
		var x accountV1
		if err = rs.Scan(&x.ID, &x.Login, &x.Role, &x.Active); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) periods(p *servicePrincipal, childID int64, page pageV1) ([]periodV1, error) {
	u, err := p.resolveFor(s.app, "acompanhamento.periodos.listar")
	if err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	if childID < 1 {
		return nil, invalidService("Selecione uma criança")
	}
	if err = s.app.authorizeChild(u, formatID(childID)); err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT b.id,m.id,m.filho,b.nome,b.inicio,b.fim,coalesce((SELECT group_concat(disciplina,',') FROM estudo_periodo_disciplinas WHERE periodo=b.id),'') FROM estudo_bimestres b JOIN matriculas m ON m.id=b.matricula WHERE m.filho=? AND b.id>? AND (?=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.filho=m.filho AND u.id=? AND u.versao=? AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY b.id LIMIT ?`, childID, page.AfterID, u.ID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []periodV1{}
	for rs.Next() {
		var x periodV1
		var ids string
		if err = rs.Scan(&x.ID, &x.EnrollmentID, &x.ChildID, &x.Name, &x.Start, &x.End, &ids); err != nil {
			return nil, err
		}
		x.DisciplineIDs = []int64{}
		if ids != "" {
			for _, value := range strings.Split(ids, ",") {
				id, e := strconv.ParseInt(value, 10, 64)
				if e != nil {
					return nil, e
				}
				x.DisciplineIDs = append(x.DisciplineIDs, id)
			}
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) alerts(p *servicePrincipal, page pageV1) ([]alertV1, error) {
	u, err := p.resolveFor(s.app, "avisos.listar")
	if err != nil {
		return nil, err
	}
	if err = s.app.authorizeResponsible(u); err != nil {
		return nil, err
	}
	page, err = validPageV1(page)
	if err != nil {
		return nil, err
	}
	rs, err := s.app.db.Query(`SELECT av.id,av.filho,av.texto FROM estudo_avisos av JOIN agenda i ON i.id=av.agenda WHERE av.id>? AND av.usuario=? AND av.ativo=1 AND av.lido_em='' AND i.estado IN ('Pendente','Em andamento') AND (av.usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=av.usuario AND x.filho=av.filho AND u.ativo=1 AND u.perfil='Responsável' AND u.versao=?)) ORDER BY av.id LIMIT ?`, page.AfterID, u.ID, u.Version, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	items := []alertV1{}
	for rs.Next() {
		var x alertV1
		if err = rs.Scan(&x.ID, &x.ChildID, &x.Text); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rs.Err()
}

func (s serviceV1) agendaPhoto(p *servicePrincipal, id int64) (photoV1, error) {
	var result photoV1
	u, err := p.resolveFor(s.app, "fotos.consultar")
	if err != nil {
		return result, err
	}
	if id < 1 {
		return result, invalidService("Foto inválida")
	}
	photo, err := s.app.getAgendaPhoto(u, formatID(id))
	if err != nil {
		return result, err
	}
	return photoV1{MIME: photo.mime, Data: photo.data}, nil
}

func (s serviceV1) noticeImage(p *servicePrincipal, id int64) (photoV1, error) {
	var result photoV1
	u, err := p.resolveFor(s.app, "comunicados.imagem")
	if err != nil {
		return result, err
	}
	if id < 1 {
		return result, invalidService("Imagem inválida")
	}
	photo, err := s.app.getNoticeImage(u, formatID(id))
	if err != nil {
		return result, err
	}
	return photoV1{MIME: photo.mime, Data: photo.data}, nil
}
