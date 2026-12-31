"""Gera um pacote de código, sem banco de dados ou configurações privadas."""
from pathlib import Path
import sys
import zipfile

root = Path(__file__).resolve().parent.parent
destination = Path(sys.argv[1]).resolve() if len(sys.argv) > 1 else root.parent / "gestor-estudo-fonte.zip"
paths = set()
for pattern in ("*.go", "*.html", "*.css", "*.js", "go.mod", "go.sum", "README.md", "ABRIR-NO-CODEX.md", "Dockerfile", ".dockerignore", ".gitignore", "compose.yaml", "compose.local.yaml", "bncc-habilidades.json", "deploy/*", "docs/**/*.md", ".github/workflows/*.yml", "scripts/*.py", "scripts/*.ps1", "scripts/*.js", "scripts/*.sh"):
    paths.update(p for p in root.glob(pattern) if p.is_file())
required = ["main.go", "go.mod", "bncc-habilidades.json", "acompanhamento.html", "planejamento.html", "push-worker.js", "curso.js", "Dockerfile", ".dockerignore", "compose.yaml"]
missing = [name for name in required if root / name not in paths]
if missing:
    raise SystemExit("Arquivos ausentes: " + ", ".join(missing))
if destination.exists():
    raise SystemExit("O pacote já existe; escolha outro nome para não sobrescrever.")
with zipfile.ZipFile(destination, "x", compression=zipfile.ZIP_DEFLATED) as archive:
    for path in sorted(paths):
        archive.write(path, path.relative_to(root).as_posix())
print(f"Pacote criado: {destination} ({len(paths)} arquivos; sem banco de dados ou .env)")
