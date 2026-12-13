package main

const schema = `
CREATE TABLE IF NOT EXISTS filhos(id INTEGER PRIMARY KEY AUTOINCREMENT,nome TEXT NOT NULL,nascimento TEXT,notas TEXT);
CREATE TABLE IF NOT EXISTS escolas(id INTEGER PRIMARY KEY AUTOINCREMENT,nome TEXT NOT NULL,tipo TEXT,telefone TEXT,email TEXT,endereco TEXT,site TEXT,coordenacao TEXT,estado TEXT,notas TEXT);
CREATE TABLE IF NOT EXISTS anos(id INTEGER PRIMARY KEY AUTOINCREMENT,ano TEXT UNIQUE NOT NULL,inicio TEXT,fim TEXT,estado TEXT);
CREATE TABLE IF NOT EXISTS matriculas(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 filho INTEGER NOT NULL REFERENCES filhos(id),
 escola INTEGER NOT NULL REFERENCES escolas(id),
 letivo INTEGER NOT NULL REFERENCES anos(id),
 nivel TEXT,turma TEXT,turno TEXT,numero TEXT,inicio TEXT,fim TEXT,estado TEXT,
 UNIQUE(filho,escola,letivo,nivel,turma,inicio));
`

var years = section{"anos", "Anos letivos", "Cadastrar ano letivo", "Editar ano letivo", "Períodos de referência para organizar o histórico escolar.",
	[]field{f("ano", "Ano de referência", "number*"), choice("estado", "Situação", "Em andamento", "Planejado", "Encerrado"), f("inicio", "Início", "date*"), f("fim", "Término", "date*")},
	[]string{"Ano", "Início", "Término", "Situação"},
	"SELECT id,ano,strftime('%d/%m/%Y',inicio),strftime('%d/%m/%Y',fim),estado FROM anos ORDER BY ano DESC"}
var enrollments = section{"matriculas", "Matrículas", "Cadastrar matrícula", "Editar matrícula", "Vincule cada filho a uma ou mais escolas por ano letivo.",
	[]field{f("filho", "Filho", "ref*"), f("escola", "Escola", "ref*"), f("letivo", "Ano letivo", "ref*"), f("nivel", "Série ou nível", "text*"), f("turma", "Turma", "text"), f("turno", "Turno", "text"), f("numero", "Número da matrícula", "text"), choice("estado", "Situação", "Ativa", "Concluída", "Transferida", "Cancelada"), f("inicio", "Início na escola", "date*"), f("fim", "Término na escola", "date")},
	[]string{"Filho", "Escola", "Ano", "Série ou nível", "Situação"},
	`SELECT m.id,f.nome,e.nome,a.ano,m.nivel,m.estado FROM matriculas m
 JOIN filhos f ON f.id=m.filho JOIN escolas e ON e.id=m.escola JOIN anos a ON a.id=m.letivo ORDER BY m.id DESC`}
var sections = []section{children, schools, years, enrollments}
var refs = map[string]string{
	"filho":  "SELECT id,nome FROM filhos ORDER BY nome",
	"escola": "SELECT id,nome FROM escolas ORDER BY nome",
	"letivo": "SELECT id,ano FROM anos ORDER BY ano DESC",
}
