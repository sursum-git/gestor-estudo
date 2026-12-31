package main

const schema = `
CREATE TABLE IF NOT EXISTS filhos(id INTEGER PRIMARY KEY AUTOINCREMENT,nome TEXT NOT NULL,nascimento TEXT,notas TEXT);
CREATE TABLE IF NOT EXISTS escolas(id INTEGER PRIMARY KEY AUTOINCREMENT,nome TEXT NOT NULL,tipo TEXT,telefone TEXT,email TEXT,endereco TEXT,site TEXT,coordenacao TEXT,estado TEXT,notas TEXT);
CREATE TABLE IF NOT EXISTS cursos(id INTEGER PRIMARY KEY AUTOINCREMENT,escola INTEGER NOT NULL REFERENCES escolas(id),nome TEXT NOT NULL COLLATE NOCASE,UNIQUE(escola,nome));
CREATE TABLE IF NOT EXISTS anos(id INTEGER PRIMARY KEY AUTOINCREMENT,ano TEXT UNIQUE NOT NULL,inicio TEXT,fim TEXT,estado TEXT);
CREATE TABLE IF NOT EXISTS matriculas(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 filho INTEGER NOT NULL REFERENCES filhos(id),
 escola INTEGER NOT NULL REFERENCES escolas(id),
 letivo INTEGER NOT NULL REFERENCES anos(id),
 nivel TEXT,turma TEXT,turno TEXT,numero TEXT,inicio TEXT,fim TEXT,estado TEXT,curso INTEGER REFERENCES cursos(id),
 UNIQUE(filho,escola,letivo,nivel,turma,inicio));
CREATE TABLE IF NOT EXISTS professores(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 nome TEXT NOT NULL, telefone TEXT NOT NULL, email TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS materias(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 matricula INTEGER NOT NULL REFERENCES matriculas(id),
 nome TEXT COLLATE NOCASE NOT NULL, professor INTEGER REFERENCES professores(id),
 UNIQUE(matricula,nome));
CREATE TABLE IF NOT EXISTS aulas(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 materia INTEGER NOT NULL REFERENCES materias(id),
 dia TEXT NOT NULL, inicio TEXT NOT NULL, fim TEXT NOT NULL,
 UNIQUE(materia,dia,inicio));
CREATE VIEW IF NOT EXISTS vinculos AS
 SELECT m.id, f.nome || ' · ' || e.nome || ' · ' || a.ano || ' · ' || m.nivel ||
 CASE WHEN m.turma <> '' THEN ' · ' || m.turma ELSE '' END || ' (#' || m.id || ')' AS descricao
 FROM matriculas m JOIN filhos f ON f.id=m.filho JOIN escolas e ON e.id=m.escola JOIN anos a ON a.id=m.letivo;
`

var years = section{"anos", "Anos letivos", "Cadastrar ano letivo", "Editar ano letivo", "Períodos de referência para organizar o histórico escolar.",
	[]field{f("ano", "Ano de referência", "number*"), choice("estado", "Situação", "Em andamento", "Planejado", "Encerrado"), f("inicio", "Início", "date*"), f("fim", "Término", "date*")},
	[]string{"Ano", "Início", "Término", "Situação"},
	"SELECT id,ano,strftime('%d/%m/%Y',inicio),strftime('%d/%m/%Y',fim),estado FROM anos ORDER BY ano DESC"}
var courses = section{"cursos", "Cursos", "Cadastrar curso", "Editar curso", "Cursos compartilhados de cada escola.", []field{f("escola", "Escola", "ref*"), f("nome", "Nome do curso", "text*")}, []string{"Curso", "Escola"}, `SELECT c.id,c.nome,e.nome FROM cursos c JOIN escolas e ON e.id=c.escola ORDER BY e.nome,c.nome`}
var enrollments = section{"matriculas", "Matrículas", "Cadastrar matrícula", "Editar matrícula", "Vincule cada filho a uma ou mais escolas por ano letivo.",
	[]field{f("filho", "Filho", "ref*"), f("escola", "Escola", "ref*"), f("curso", "Curso da escola (opcional)", "ref"), f("letivo", "Ano letivo", "ref*"), f("nivel", "Série ou nível", "text*"), f("turma", "Turma", "text"), {Key: "turno", Label: "Turno", Kind: "select", Options: []string{"Manhã", "Tarde", "Noite", "Integral"}}, f("numero", "Número da matrícula", "text"), choice("estado", "Situação", "Ativa", "Concluída", "Transferida", "Cancelada"), f("inicio", "Início na escola", "date*"), f("fim", "Término na escola", "date")},
	[]string{"Filho", "Escola", "Ano", "Série ou nível", "Situação"},
	`SELECT m.id,f.nome,e.nome,a.ano,m.nivel,m.estado FROM matriculas m
 JOIN filhos f ON f.id=m.filho JOIN escolas e ON e.id=m.escola JOIN anos a ON a.id=m.letivo ORDER BY m.id DESC`}
var sections = []section{children, schools, years, courses, enrollments, teachers, subjects, lessons, schoolDays, agenda}
var refs = map[string]string{
	"dia_id":    "SELECT d.id,strftime('%d/%m/%Y',d.data) || ' · ' || v.descricao,d.matricula FROM dias d JOIN vinculos v ON d.matricula=v.id ORDER BY d.data DESC,v.descricao",
	"professor": "SELECT id,nome || ' (#' || id || ')' FROM professores ORDER BY nome",
	"matricula": "SELECT id,descricao FROM vinculos ORDER BY descricao",
	"materia":   "SELECT t.id,t.nome || ' — ' || v.descricao FROM materias t JOIN vinculos v ON v.id=t.matricula ORDER BY v.descricao,t.nome",
	"filho":     "SELECT id,nome FROM filhos ORDER BY nome",
	"escola":    "SELECT id,nome FROM escolas ORDER BY nome",
	"curso":     "SELECT c.id,c.nome || ' · ' || e.nome,c.escola FROM cursos c JOIN escolas e ON e.id=c.escola ORDER BY e.nome,c.nome",
	"letivo":    "SELECT id,ano FROM anos ORDER BY ano DESC",
}
