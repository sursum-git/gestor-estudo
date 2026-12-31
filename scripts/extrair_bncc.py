"""Gera o índice de consulta a partir do banco da edição dados-2026.08 do projeto BNCC Dados."""
import json
import sqlite3
from pathlib import Path

root = Path(__file__).resolve().parent.parent
db = sqlite3.connect(f"file:{(root / 'bncc-fonte.sqlite').as_posix()}?mode=ro", uri=True)
queries = [
    ("Educação Infantil", "SELECT o.codigo,o.texto,coalesce(c.nome,''),coalesce(r.nome,o.grupo_etario),coalesce(o.fonte_localizador_pdf,'') FROM objetivo_ei o LEFT JOIN campo_experiencias c ON c.id=o.campo_experiencias LEFT JOIN recorte_temporal r ON r.id=o.grupo_etario"),
    ("Ensino Fundamental", "SELECT h.codigo,h.texto,coalesce(c.nome,''),coalesce((SELECT group_concat(ano, ', ') FROM habilidade_ef_ano a WHERE a.codigo=h.codigo),''),coalesce(h.fonte_localizador_pdf,'') FROM habilidade_ef h LEFT JOIN componente_curricular c ON c.id=h.componente"),
    ("Ensino Médio", "SELECT h.codigo,h.texto,coalesce(c.nome,a.nome,''),'1º ao 3º ano',coalesce(h.fonte_localizador_pdf,'') FROM habilidade_em h LEFT JOIN componente_curricular c ON c.id=h.componente LEFT JOIN area_conhecimento a ON a.id=h.area"),
    ("Computação", "SELECT x.codigo,x.texto,coalesce(e.nome,'Computação'),coalesce((SELECT group_concat(ano, ', ') FROM aprendizagem_computacao_ano a WHERE a.codigo=x.codigo),x.grupo_etario,''),coalesce(x.fonte_localizador_pdf,'') FROM aprendizagem_computacao x LEFT JOIN eixo_computacao e ON e.id=x.eixo"),
]
items = []
for stage, query in queries:
    for code, text, subject, year, source in db.execute(query):
        items.append(dict(codigo=code, texto=text, disciplina=subject, etapa=stage, ano=year, fonte=source))
if len(items) != 1721 or len({item['codigo'] for item in items}) != 1721:
    raise ValueError("A edição de origem não possui as 1721 habilidades esperadas")
for table in ("competencia_geral", "competencia_especifica", "competencia_computacao"):
    columns = {column[1] for column in db.execute(f"PRAGMA table_info({table})")}
    source = "coalesce(fonte_localizador_pdf,'')" if "fonte_localizador_pdf" in columns else "'Complemento Computação (2022)'"
    for ident, text, reference in db.execute(f"SELECT id,texto,{source} FROM {table}"):
        items.append(dict(codigo=ident, texto=text, disciplina=table.replace('_', ' ').capitalize(), etapa="Competências", ano="", fonte=reference, tipo="competencia"))
if len(items) != 1850:
    raise ValueError("Quantidade inesperada de competências")
for table in ("contexto_organizacao", "objeto_computacao", "direito_aprendizagem", "campo_experiencias", "area_conhecimento", "componente_curricular"):
    columns = {column[1] for column in db.execute(f"PRAGMA table_info({table})")}
    source = "coalesce(fonte_localizador_pdf,'')" if "fonte_localizador_pdf" in columns else "'Estrutura curricular da BNCC'"
    for ident, name, reference in db.execute(f"SELECT id,nome,{source} FROM {table}"):
        items.append(dict(codigo=ident, texto=name, disciplina=table.replace('_', ' ').capitalize(), etapa="Estrutura curricular", ano="", fonte=reference, tipo="estrutura"))
if len(items) != 2829:
    raise ValueError("Quantidade inesperada de registros da estrutura curricular")
with (root / "bncc-habilidades.json").open("w", encoding="utf-8", newline="\n") as output:
    json.dump(items, output, ensure_ascii=False, separators=(",", ":"))
