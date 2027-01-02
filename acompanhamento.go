package main

import (
	"database/sql"
	_ "embed"
	"html/template"
	"net/http"
	"time"
)

const acompanhamentoSchema = `
CREATE TABLE IF NOT EXISTS estudo_bimestres(id INTEGER PRIMARY KEY, matricula INTEGER NOT NULL REFERENCES matriculas(id) ON DELETE CASCADE, nome TEXT NOT NULL, inicio TEXT NOT NULL, fim TEXT NOT NULL, UNIQUE(matricula,nome), CHECK(inicio<=fim));
CREATE UNIQUE INDEX IF NOT EXISTS estudo_periodo_matricula ON estudo_bimestres(id,matricula);
CREATE TABLE IF NOT EXISTS estudo_periodo_disciplinas(periodo INTEGER NOT NULL, disciplina INTEGER NOT NULL, matricula INTEGER NOT NULL, PRIMARY KEY(periodo,disciplina), FOREIGN KEY(periodo,matricula) REFERENCES estudo_bimestres(id,matricula) ON DELETE CASCADE, FOREIGN KEY(disciplina,matricula) REFERENCES materias(id,matricula) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS estudo_materias(id INTEGER PRIMARY KEY, disciplina INTEGER NOT NULL REFERENCES materias(id) ON DELETE CASCADE, nome TEXT NOT NULL COLLATE NOCASE, situacao TEXT NOT NULL DEFAULT 'Pendente', observacoes TEXT NOT NULL DEFAULT '', estudado_em TEXT NOT NULL DEFAULT '', aprendido_em TEXT NOT NULL DEFAULT '', UNIQUE(disciplina,nome), CHECK(situacao IN ('Pendente','Em estudo','Estudada','Aprendida','Revisar')));
CREATE TABLE IF NOT EXISTS estudo_materia_tarefa(materia INTEGER NOT NULL REFERENCES estudo_materias(id) ON DELETE CASCADE, tarefa INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE, PRIMARY KEY(materia,tarefa));
CREATE TABLE IF NOT EXISTS estudo_catalogo_materias(id INTEGER PRIMARY KEY, turma INTEGER NOT NULL REFERENCES turmas(id) ON DELETE CASCADE, turno TEXT NOT NULL DEFAULT '', disciplina TEXT NOT NULL COLLATE NOCASE, nome TEXT NOT NULL COLLATE NOCASE, UNIQUE(turma,turno,disciplina,nome));
CREATE TABLE IF NOT EXISTS estudo_materia_bncc(materia INTEGER NOT NULL REFERENCES estudo_materias(id) ON DELETE CASCADE, codigo TEXT NOT NULL COLLATE NOCASE, PRIMARY KEY(materia,codigo));
CREATE TABLE IF NOT EXISTS estudo_materia_eventos(materia INTEGER NOT NULL REFERENCES estudo_materias(id) ON DELETE CASCADE, situacao TEXT NOT NULL, data TEXT NOT NULL, PRIMARY KEY(materia,situacao,data));
INSERT OR IGNORE INTO estudo_materia_eventos(materia,situacao,data) SELECT id,'Estudada',estudado_em FROM estudo_materias WHERE estudado_em<>'';
INSERT OR IGNORE INTO estudo_materia_eventos(materia,situacao,data) SELECT id,'Aprendida',aprendido_em FROM estudo_materias WHERE aprendido_em<>'';
CREATE TRIGGER IF NOT EXISTS estudo_registra_materia AFTER UPDATE OF situacao ON estudo_materias WHEN NEW.situacao<>OLD.situacao AND NEW.situacao IN ('Em estudo','Estudada','Aprendida') BEGIN INSERT OR IGNORE INTO estudo_materia_eventos(materia,situacao,data) VALUES(NEW.id,NEW.situacao,date('now','localtime')); END;
CREATE TABLE IF NOT EXISTS estudo_conclusoes(id INTEGER PRIMARY KEY, tarefa INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE, data TEXT NOT NULL);
CREATE TRIGGER IF NOT EXISTS estudo_registra_conclusao AFTER UPDATE OF estado ON agenda WHEN NEW.estado='Concluído' AND OLD.estado<>'Concluído' BEGIN INSERT INTO estudo_conclusoes(tarefa,data) VALUES(NEW.id,date('now','localtime')); END;
CREATE TRIGGER IF NOT EXISTS estudo_registra_conclusao_nova AFTER INSERT ON agenda WHEN NEW.estado='Concluído' BEGIN INSERT INTO estudo_conclusoes(tarefa,data) VALUES(NEW.id,date('now','localtime')); END;
`

func migrateCatalogoMaterias(db *sql.DB) error {
	var exists bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('estudo_catalogo_materias') WHERE name='turno')`).Scan(&exists); err != nil || exists {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE estudo_catalogo_novo(id INTEGER PRIMARY KEY, turma INTEGER NOT NULL REFERENCES turmas(id) ON DELETE CASCADE, turno TEXT NOT NULL DEFAULT '', disciplina TEXT NOT NULL COLLATE NOCASE, nome TEXT NOT NULL COLLATE NOCASE, UNIQUE(turma,turno,disciplina,nome)); INSERT INTO estudo_catalogo_novo(id,turma,turno,disciplina,nome) SELECT id,turma,'',disciplina,nome FROM estudo_catalogo_materias; DROP TABLE estudo_catalogo_materias; ALTER TABLE estudo_catalogo_novo RENAME TO estudo_catalogo_materias;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

//go:embed acompanhamento.html
var acompanhamentoHTML string
var acompanhamentoTemplate = template.Must(template.New("acompanhamento").Funcs(template.FuncMap{"listStates": func() []string { return []string{"Pendente", "Em estudo", "Estudada", "Aprendida", "Revisar"} }, "dataBR": func(s string) string {
	if d, e := time.Parse(time.DateOnly, s); e == nil {
		return d.Format("02/01/2006")
	}
	return s
}}).Parse(acompanhamentoHTML))

type acompanhamentoView struct {
	User                                                                                       identity
	Child, Start, End, Error, SelectedPeriod                                                   string
	Children, Enrollments, Disciplines, Subjects, Tasks, Periods, Pending, Exams, CatalogItems []row
	Finished, DisciplinesStudied, Studied, Learned, Remaining                                  int
	PendingRegistrations                                                                       int
	Catalog                                                                                    bool
	PeriodViews                                                                                []periodView
	ReferenceToday                                                                             string
	ReferenceActive                                                                            bool
}

func (a *app) acompanhamento(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID != 0 && u.Role != "Responsável" {
		http.NotFound(w, r)
		return
	}
	v := acompanhamentoView{User: u, Catalog: r.URL.Path == "/cadastros"}
	var err error
	if u.ID == 0 {
		v.PendingRegistrations, err = a.countPendingRegistrations(u)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
	}
	v.Children, err = a.listAccessibleChildren(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Child = r.URL.Query().Get("filho")
	if v.Child == "" && len(v.Children) > 0 {
		v.Child = v.Children[0].ID
	}
	allowed := v.Child == "" && len(v.Children) == 0
	for _, c := range v.Children {
		if c.ID == v.Child {
			allowed = true
		}
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	if r.Method == "POST" {
		if v.Child == "" {
			http.Error(w, "Selecione uma criança", 400)
			return
		}
		var saveErr error
		if r.FormValue("acao") == "periodo" {
			saveErr = a.savePeriodForm(u, v.Child, r)
		} else {
			saveErr = a.applyAcompanhamento(u, v.Child, commandFromForm(r.PostForm))
		}
		if err := saveErr; err != nil {
			respondServiceError(w, r, err)
			return
		}
		http.Redirect(w, r, "/acompanhamento?filho="+v.Child, http.StatusSeeOther)
		return
	}
	if v.Child != "" {
		now, active, err := a.referenceNow(v.Child)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		v.ReferenceToday, v.ReferenceActive = now.Format(time.DateOnly), active
		period := r.URL.Query().Get("periodo")
		if period == "" {
			period = r.URL.Query().Get("bimestre") // Compatibilidade com links antigos.
		}
		data, err := a.loadStudyOverview(u, v.Child, period, now)
		if err != nil {
			respondServiceError(w, r, err)
			return
		}
		v.Enrollments, v.Disciplines, v.CatalogItems, v.Subjects, v.Tasks, v.Periods, v.Pending, v.Exams = data.Enrollments, data.Disciplines, data.CatalogItems, data.Subjects, data.Tasks, data.Periods, data.Pending, data.Exams
		v.Start, v.End, v.SelectedPeriod = data.Start, data.End, data.SelectedPeriod
		v.PeriodViews = data.PeriodViews
		v.Finished, v.DisciplinesStudied, v.Studied, v.Learned, v.Remaining = data.Finished, data.DisciplinesStudied, data.Studied, data.Learned, data.Remaining
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err = acompanhamentoTemplate.Execute(w, v); err != nil {
		return
	}
}
