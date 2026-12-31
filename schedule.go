package main

var days = []string{"Segunda-feira", "Terça-feira", "Quarta-feira", "Quinta-feira", "Sexta-feira", "Sábado", "Domingo"}

var teachers = section{
	"professores", "Professores", "Cadastrar professor", "Editar professor", "Cadastre os professores para vinculá-los às disciplinas.",
	[]field{f("nome", "Nome completo", "text*"), f("telefone", "Telefone", "tel"), f("email", "E-mail", "email")},
	[]string{"Professor(a)", "Telefone", "E-mail"},
	"SELECT id,nome,telefone,email FROM professores ORDER BY nome COLLATE NOCASE",
}

var subjects = section{
	"materias", "Disciplinas", "Cadastrar disciplina", "Editar disciplina", "Associe cada disciplina à matrícula do aluno.",
	[]field{f("matricula", "Matrícula", "ref*"), f("nome", "Disciplina", "text*"), f("professor", "Professor(a)", "ref")},
	[]string{"Disciplina", "Matrícula", "Professor(a)"},
	"SELECT t.id,t.nome,v.descricao,coalesce(p.nome,'') FROM materias t LEFT JOIN professores p ON p.id=t.professor JOIN vinculos v ON v.id=t.matricula ORDER BY v.descricao,t.nome",
}
var lessons = section{
	"aulas", "Grade semanal", "Adicionar aula", "Editar aula", "As aulas se repetem toda semana. Os horários são opcionais.",
	[]field{f("materia", "Disciplina", "ref*"), choice("dia", "Dia da semana", days...), f("inicio", "Início", "time"), f("fim", "Término", "time")},
	nil,
	`SELECT a.id,t.nome,a.dia,a.inicio,a.fim,v.descricao,coalesce(p.nome,'') FROM aulas a
 JOIN materias t ON a.materia=t.id LEFT JOIN professores p ON p.id=t.professor JOIN vinculos v ON t.matricula=v.id`,
}

type dayPlan struct {
	Name    string
	Classes []row
}

func (a *app) week(u identity, v *view, filter string) error {
	s, err := a.getAdminWeeklySchedule(u, filter)
	if err != nil {
		return err
	}
	v.Options["matricula"] = s.Options
	v.Filter = s.Filter
	v.Rows = s.Rows
	v.Week = s.Days
	v.Counts["materias"] = s.SubjectCount
	return nil
}

func (a *app) checkSchedule(key string, v recordCommand) (string, error) {
	m := v.Values
	var conflict bool
	if key == "materias" {
		if v.ID == "" {
			return "", nil
		}
		err := a.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM materias t JOIN aulas a ON a.materia=t.id
   WHERE t.id=? AND t.matricula<>?)`, v.ID, m["matricula"]).Scan(&conflict)
		if conflict {
			return "Remova as aulas desta disciplina antes de mudar a matrícula.", nil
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
