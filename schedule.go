package main

var days = []string{"Segunda-feira", "Terça-feira", "Quarta-feira", "Quinta-feira", "Sexta-feira", "Sábado", "Domingo"}

var teachers = section{
	"professores", "Professores", "Cadastrar professor", "Editar professor", "Cadastre os professores para vinculá-los às matérias.",
	[]field{f("nome", "Nome completo", "text*"), f("telefone", "Telefone", "tel"), f("email", "E-mail", "email")},
	[]string{"Professor(a)", "Telefone", "E-mail"},
	"SELECT id,nome,telefone,email FROM professores ORDER BY nome COLLATE NOCASE",
}

var subjects = section{
	"materias", "Matérias", "Cadastrar matéria", "Editar matéria", "Associe cada matéria à matrícula do aluno.",
	[]field{f("matricula", "Matrícula", "ref*"), f("nome", "Matéria", "text*"), f("professor", "Professor(a)", "ref")},
	[]string{"Matéria", "Matrícula", "Professor(a)"},
	"SELECT t.id,t.nome,v.descricao,coalesce(p.nome,'') FROM materias t LEFT JOIN professores p ON p.id=t.professor JOIN vinculos v ON v.id=t.matricula ORDER BY v.descricao,t.nome",
}
var lessons = section{
	"aulas", "Grade semanal", "Adicionar aula", "Editar aula", "As aulas se repetem toda semana. Os horários são opcionais.",
	[]field{f("materia", "Matéria", "ref*"), choice("dia", "Dia da semana", days...), f("inicio", "Início", "time"), f("fim", "Término", "time")},
	nil,
	`SELECT a.id,t.nome,a.dia,a.inicio,a.fim,v.descricao,coalesce(p.nome,'') FROM aulas a
 JOIN materias t ON a.materia=t.id LEFT JOIN professores p ON p.id=t.professor JOIN vinculos v ON t.matricula=v.id`,
}

type dayPlan struct {
	Name    string
	Classes []row
}

func (a *app) week(v *view, filter string) error {
	options, err := a.list(refs["matricula"])
	if err != nil {
		return err
	}
	v.Options["matricula"] = options
	for _, o := range options {
		if o.ID == filter {
			v.Filter = filter
		}
	}
	rows, err := a.list(lessons.Query+" WHERE (?='' OR v.id=?) ORDER BY a.inicio='',a.inicio,t.nome", v.Filter, v.Filter)
	if err != nil {
		return err
	}
	v.Rows = rows
	for _, name := range days {
		day := dayPlan{Name: name}
		for _, r := range rows {
			if r.Cells[1] == name {
				day.Classes = append(day.Classes, r)
			}
		}
		v.Week = append(v.Week, day)
	}
	var n int
	err = a.db.QueryRow("SELECT count(*) FROM materias WHERE (?='' OR matricula=?)", v.Filter, v.Filter).Scan(&n)
	v.Counts["materias"] = n
	return err
}

func (a *app) checkSchedule(key string, v view) (string, error) {
	m := v.Values
	var conflict bool
	if key == "materias" {
		if v.ID == "" {
			return "", nil
		}
		err := a.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM materias t JOIN aulas a ON a.materia=t.id
   WHERE t.id=? AND t.matricula<>?)`, v.ID, m["matricula"]).Scan(&conflict)
		if conflict {
			return "Remova as aulas desta matéria antes de mudar a matrícula.", nil
		}
		return "", err
	}
	if m["inicio"] == "" {
		return "", nil
	}
	err := a.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM aulas a JOIN materias t ON t.id=a.materia
 WHERE t.matricula=(SELECT matricula FROM materias WHERE id=?) AND a.dia=? AND a.id<>?
 AND a.inicio < ? AND a.fim > ?)`, m["materia"], m["dia"], v.ID, m["fim"], m["inicio"]).Scan(&conflict)
	if conflict {
		return "Já existe uma aula nesse horário para esta matrícula.", nil
	}
	return "", err
}
