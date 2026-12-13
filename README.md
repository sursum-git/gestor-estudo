# Gestor de Estudos

Painel familiar em português para uso exclusivo do responsável. Uma criança pode ter várias matrículas em escolas diferentes no mesmo ano. Go serve o HTML e o CSS incorporados ao executável e grava os dados em SQLite.

## Executar localmente

Requer Go 1.26.6 ou mais recente, CGO e um compilador C como GCC. No Bash, a partir da pasta do projeto, execute

```bash
go test ./...
go build -o gestor-estudo .
read -rsp 'Senha do responsável (mínimo 12 caracteres) ' GESTOR_SENHA
echo
GESTOR_SENHA="$GESTOR_SENHA" ./gestor-estudo
```

Abra http://127.0.0.1:3000 e use a senha informada. Há um único responsável. A senha é definida a cada inicialização. Sessões duram até 12 horas e terminam quando o processo é reiniciado.

Para alterar o endereço, configure GESTOR_ADDR. Para acesso remoto, use um proxy com HTTPS, mantenha a porta interna privada e defina GESTOR_HTTPS=1 para exigir cookies seguros.

## Primeiro uso

1. Cadastre os filhos e as instituições.
2. Crie o ano letivo com as datas de referência da família.
3. Crie uma matrícula por vínculo. As datas de cada escola podem variar.
4. Em transferências, edite a situação para Transferida e registre a data final. Crie outra matrícula na escola de destino. Excluir uma matrícula apaga esse vínculo permanentemente.

## Privacidade

O banco em `data/gestor.db` fica no computador que executa o serviço, sem criptografia própria. Proteja o disco e as cópias de segurança. Para fazer backup, pare a aplicação e copie a pasta data inteira. Para restaurar, use a cópia com o serviço parado. Nunca publique senhas, bancos, fotos ou dados reais de crianças em commits, Issues ou anexos.

## Quadro de tarefas

| Etapa | Issue | Versão |
| --- | --- | --- |
| Concluída | [#1 Acesso do responsável](https://github.com/sursum-git/gestor-estudo/issues/1) | v0.1.0 |
| Concluída | [#2 Filhos e escolas](https://github.com/sursum-git/gestor-estudo/issues/2) | v0.1.0 |
| Concluída | [#3 Anos letivos e matrículas](https://github.com/sursum-git/gestor-estudo/issues/3) | v0.1.0 |
| Concluída | [#4 Painel e publicação](https://github.com/sursum-git/gestor-estudo/issues/4) | v0.1.0 |
| Planejada | [#5 Disciplinas](https://github.com/sursum-git/gestor-estudo/issues/5) | A definir |
| Planejada | [#6 Rotina de estudos](https://github.com/sursum-git/gestor-estudo/issues/6) | A definir |

Abra uma Issue por tarefa, cite seu número no commit e agrupe as entregas em um milestone. Registre as Issues incluídas nas notas de cada release. Confira as [tarefas abertas](https://github.com/sursum-git/gestor-estudo/issues) e o [histórico de versões](https://github.com/sursum-git/gestor-estudo/releases).
