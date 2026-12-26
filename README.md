# Gestor de Estudos

Painel familiar em português com contas para responsáveis e professores particulares. Uma criança pode ter várias matrículas em escolas diferentes no mesmo ano. Go serve o HTML e o CSS incorporados ao executável e grava os dados em SQLite.

## Executar localmente

Requer Go 1.26.6 ou mais recente, CGO e um compilador C como GCC. No Bash, a partir da pasta do projeto, execute

```bash
go test ./...
go build -o gestor-estudo .
read -rsp 'Senha do responsável (mínimo 12 caracteres) ' GESTOR_SENHA
echo
GESTOR_SENHA="$GESTOR_SENHA" ./gestor-estudo
```

Abra http://127.0.0.1:3000 e entre com o usuário `admin` e a senha definida em `GESTOR_SENHA` na inicialização. Sessões duram até 12 horas e terminam quando o processo é reiniciado.

Para alterar o endereço, configure GESTOR_ADDR. Para acesso remoto, use um proxy com HTTPS, mantenha a porta interna privada e defina GESTOR_HTTPS=1 para exigir cookies seguros.

## Usuários e permissões

Em **Usuários**, o administrador cadastra um nome de usuário e uma senha por pessoa e seleciona os filhos autorizados. Várias pessoas podem acompanhar o mesmo filho. Cada novo filho precisa ser vinculado explicitamente. O cadastro de um professor em **Professores** não concede acesso.

- O administrador mantém todos os cadastros e gerencia as contas.
- Responsáveis consultam os dados escolares, as fotos, os recados e o histórico dos filhos vinculados.
- Professores particulares consultam matérias, grade, estudos, lições, entregas, avaliações, apresentações e materiais dos filhos vinculados. A descrição dessas atividades é visível, por isso evite incluir ali informações privadas.

Use o lápis para trocar a senha ou os vínculos. Desmarque **Acesso ativo** para revogar a conta. Salvar alterações invalida as sessões anteriores da pessoa. As senhas das contas adicionais são verificadas com PBKDF2-HMAC-SHA256 e salt aleatório por senha.

## Primeiro uso

1. Cadastre os filhos e as instituições.
2. Crie o ano letivo com as datas de referência da família.
3. Crie uma matrícula por vínculo. As datas de cada escola podem variar.
4. Em transferências, edite a situação para Transferida e registre a data final. Crie outra matrícula na escola de destino. Excluir uma matrícula apaga esse vínculo permanentemente.

## Matérias e grade semanal

1. Cadastre o professor em **Professores**. Telefone e e-mail são opcionais.
2. Em **Matérias**, selecione a matrícula, informe a matéria e escolha o professor. Se ainda não souber quem dará a aula, você pode vinculá-lo depois.
3. Use **＋ Aula** na matéria ou escolha o dia em **Grade semanal**. Preencha início e término ou deixe os dois em branco. Adicione uma aula para cada dia em que a matéria se repete.
4. Filtre a grade por matrícula para ver uma escola e um aluno de cada vez. O sistema verifica conflitos de horário dentro da mesma matrícula.

## Agenda

Em **Dias escolares → Novo dia escolar**, escolha matrícula e data. Cada matrícula tem um registro por dia. A frequência pode ficar sem informação ou registrar presença, falta, falta programada, atraso ou saída antecipada. Use o lápis para atualizar o motivo e o histórico.

Abra o dia, escolha as fotos do caderno e clique em **Salvar fotos**. Cada foto é um item independente. São aceitos até 8 arquivos JPEG ou PNG por envio, até 12 MB e 25 megapixels por imagem, com limite de 32 MB por requisição. As fotos originais, inclusive possíveis metadados de localização, ficam no SQLite e nas cópias do banco. O acesso exige login.

Em **Adicionar item**, consulte as fotos do dia e escolha a matéria, se necessário. Preencha o tipo e o título. A data do compromisso ou da entrega é opcional e pode ser diferente do dia escolar. Na migração, a data antiga é mantida como prazo e usada para identificar o dia inicial. Corrija o dia no item se necessário. Use o campo de conteúdo para registrar capítulos, páginas, instruções ou o texto de um recado. O horário é opcional.

A agenda mostra primeiro os itens pendentes ou em andamento, por data. Use o lápis para atualizar a situação. Marque um recado como **Ciente** ou uma tarefa como **Concluído**. Filtre por matrícula, tipo ou situação. Os lembretes ficam na agenda, sem envio de notificações.

## Comunicados

Em **Comunicados**, registre a data de recebimento, o texto e o público: a turma ou a escola da matrícula escolhida. Os comunicados são distintos dos recados individuais. No detalhe, o autor ou administrador pode anexar imagens JPEG ou PNG e registrar atualizações, preservando os textos anteriores no histórico. O responsável pode criar tarefas vinculadas ao comunicado para seus próprios filhos; os detalhes mostram somente as tarefas que ele está autorizado a consultar. As imagens e os comunicados respeitam o mesmo público escolhido.

## Agenda compartilhada da turma

Responsáveis que tenham filhos em matrículas ativas da mesma escola, ano letivo, série e turma podem compartilhar deveres, provas, materiais e recados. O campo **Turma** da matrícula cria ou reutiliza esse grupo automaticamente.

Em **Agenda compartilhada**, publique somente informações comuns da sala. Cada responsável pode confirmar um item e copiá-lo para o dia escolar do próprio filho. A cópia mantém a disciplina quando houver uma matéria com o mesmo nome naquela matrícula. Frequência, fotos, observações e demais dados individuais nunca são compartilhados.

O administrador pode vincular uma conta de professor particular às turmas em **Usuários**. O professor publica nas turmas vinculadas, com identificação da origem. Responsáveis podem sinalizar divergências, e o administrador pode resolvê-las. O autor ou administrador pode editar o item; cópias já feitas não são alteradas. Os demais responsáveis ativos da turma recebem avisos internos para novos itens e alterações, visíveis na própria agenda compartilhada.

## Privacidade

O banco em `data/gestor.db` fica no computador que executa o serviço, sem criptografia própria. Proteja o disco e as cópias de segurança. Para fazer backup, pare a aplicação e copie a pasta data inteira. Para restaurar, use a cópia com o serviço parado. Nunca publique senhas, bancos, fotos ou dados reais de crianças em commits, Issues ou anexos.

## Quadro de tarefas

| Etapa | Issue | Versão |
| --- | --- | --- |
| Concluída | [#1 Acesso do responsável](https://github.com/sursum-git/gestor-estudo/issues/1) | v0.1.0 |
| Concluída | [#2 Filhos e escolas](https://github.com/sursum-git/gestor-estudo/issues/2) | v0.1.0 |
| Concluída | [#3 Anos letivos e matrículas](https://github.com/sursum-git/gestor-estudo/issues/3) | v0.1.0 |
| Concluída | [#4 Painel e publicação](https://github.com/sursum-git/gestor-estudo/issues/4) | v0.1.0 |
| Concluída | [#5 Disciplinas](https://github.com/sursum-git/gestor-estudo/issues/5) | `fe56c5c` |
| Concluída | [#6 Rotina de estudos](https://github.com/sursum-git/gestor-estudo/issues/6) | `fe56c5c` |

Abra uma Issue por tarefa, cite seu número no commit e agrupe as entregas em um milestone. Registre as Issues incluídas nas notas de cada release. Confira as [tarefas abertas](https://github.com/sursum-git/gestor-estudo/issues) e o [histórico de versões](https://github.com/sursum-git/gestor-estudo/releases).

## Hospedagem

Consulte o [guia da Oracle Cloud](deploy/ORACLE.md) para HTTPS, atualizações pelo GitHub e backups externos.
