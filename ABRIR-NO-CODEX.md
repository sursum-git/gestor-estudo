# Gestor de Estudos no Codex local

Abra a pasta que contém este arquivo no Codex. O código está na branch work. A configuração para Oracle é opcional. O servidor Ubuntu com Apache é um projeto de implantação separado. O teste local dispensa domínio, certificado e acesso SSH.

## Primeiro teste com Docker Desktop ou Docker Engine e Compose

Se quiser manter os cadastros do Cloud, antes da primeira execução crie a pasta data e coloque nela o arquivo gestor.db baixado separadamente. Não substitua um banco existente. Caso contrário, o programa cria um banco vazio.

Crie um arquivo .env nesta pasta, com uma linha GESTOR_SENHA= seguida de uma senha nova e aleatória de pelo menos 12 caracteres. O arquivo já está ignorado pelo Git. No Linux, inclua também GESTOR_UID e GESTOR_GID com os números retornados por id -u e id -g e crie a pasta data como seu usuário antes de iniciar.

Execute na pasta do projeto

```sh
docker compose -f compose.local.yaml up -d --build
```

Abra http://127.0.0.1:3000 e entre com admin e a nova senha. Caso a porta esteja ocupada, defina GESTOR_PORT=3100 no .env e use a porta 3100. Para parar, execute docker compose -f compose.local.yaml down. O banco fica na pasta data.

Sem Docker, use as instruções de Go no README.md. Nunca envie o banco, fotos ou o arquivo .env ao GitHub.
