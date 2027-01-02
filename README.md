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

Para gerar um pacote de código sem bancos nem credenciais, execute `python scripts/empacotar.py`. O arquivo ZIP resultante inclui os arquivos incorporados e os testes. A implantação com Docker Compose precisa de um domínio público, DNS apontado para o servidor, portas 80 e 443 abertas e variáveis privadas configuradas no servidor; veja [o guia de implantação](deploy/ORACLE.md). A instalação inicial cria um banco vazio. Para migrar dados existentes é necessário planejar a cópia do banco e testar a restauração separadamente.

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

A agenda mostra primeiro os itens pendentes ou em andamento, por data. Use o lápis para atualizar a situação. Marque um recado como **Ciente** ou uma tarefa como **Concluído**. Filtre por matrícula, tipo ou situação. Os avisos configuráveis de estudo e prazo ficam no planejamento, com confirmação de leitura e opções de notificação.

## Planejamento e avisos de estudo

Em **Planejamento de estudos**, configure para cada criança os minutos disponíveis por dia da semana e os minutos reservados para outras atividades. Um ajuste de data substitui a rotina apenas naquele dia; use-o, por exemplo, para um sábado extra. As tarefas pendentes permitem informar duração, antecedência do lembrete, prazo corrigido e minutos já estudados. O sistema procura a próxima aula para dever de casa sem prazo informado, considera aulas extraordinárias cadastradas e distribui o tempo disponível até o dia anterior à entrega. Datas não letivas cadastradas no calendário são ignoradas na grade semanal. Confira alterações ainda não cadastradas e, se necessário, informe o prazo corrigido. O plano considera até um ano à frente e informa o tempo que não coube.

Os avisos de estudo e de prazo aparecem no sistema para cada responsável e podem ser marcados como lidos. Uma tarefa pendente também gera um aviso separado quando o prazo vence, mesmo que o lembrete anterior tenha sido lido. Sem horário definido, o atraso começa no dia seguinte; com horário, começa quando ele é atingido. O aviso de atraso segue a configuração de e-mail do tipo de tarefa. O e-mail informa o nome da criança, a descrição do aviso e, quando houver matéria, a próxima aula calculada a partir da grade, do calendário cadastrado e das aulas extras. Feriados ainda não registrados não são identificados automaticamente. Notificações no navegador exigem ativação e permissão, e funcionam enquanto uma página do sistema estiver aberta. O endereço de e-mail é configurável por responsável. Cada responsável pode definir o tempo de espera para avisos não lidos por tipo de tarefa; na ausência de regra específica, vale o intervalo padrão da conta, inicialmente 1440 minutos (24 horas). O sistema precisa estar ligado para gerar os avisos e enviar e-mails; sem configuração SMTP, o e-mail não será enviado.

Para habilitar o e-mail, configure no ambiente do processo `GESTOR_SMTP_HOST`, `GESTOR_SMTP_PORTA` (padrão 587), `GESTOR_SMTP_REMETENTE` e, se exigido pelo provedor, `GESTOR_SMTP_USUARIO` e `GESTOR_SMTP_SENHA`. O servidor precisa suportar STARTTLS. Configure também o endereço do destinatário em **Planejamento de estudos**; nunca inclua senhas no repositório. Avisos de tarefas concluídas deixam de ser enviados. As tentativas malsucedidas são repetidas enquanto o sistema estiver em execução.

Para incluir o link direto da tarefa nos e-mails, configure `GESTOR_URL_PUBLICA` com a origem HTTPS do sistema, por exemplo `https://estudos.exemplo.com.br`. O Compose principal deriva esse endereço de `SITE_HOST`; instalações que usam outro Compose devem definir a variável explicitamente. Sem uma origem HTTPS válida, o e-mail continua sendo enviado sem link. O destinatário precisa entrar na conta, e o acesso à tarefa é verificado novamente após o login.

Na tela de acesso, responsáveis podem solicitar cadastro. A conta permanece inativa e sem crianças vinculadas até o administrador revisá-la em **Usuários**, confirmar a identidade e selecionar os vínculos. O e-mail informado no pedido não é verificado automaticamente. Em **Alterar minha senha**, cada usuário informa a senha atual e define uma nova; sessões e chaves de integração anteriores deixam de funcionar. A senha administrativa alterada fica protegida no banco, e a variável `GESTOR_SENHA` serve apenas para a primeira configuração enquanto não houver senha administrativa definida no banco. Inclua o banco e as configurações privadas nos backups e teste a restauração.

## Comunicados

Em **Comunicados**, registre a data de recebimento, o texto e o público: a turma ou a escola da matrícula escolhida. Os comunicados são distintos dos recados individuais. No detalhe, o autor ou administrador pode anexar imagens JPEG ou PNG e registrar atualizações, preservando os textos anteriores no histórico. O responsável pode criar tarefas vinculadas ao comunicado para seus próprios filhos; os detalhes mostram somente as tarefas que ele está autorizado a consultar. As imagens e os comunicados respeitam o mesmo público escolhido.

## Agenda compartilhada da turma

Responsáveis que tenham filhos em matrículas ativas da mesma escola, ano letivo, série e turma podem compartilhar deveres, provas, materiais e recados. O campo **Turma** da matrícula cria ou reutiliza esse grupo automaticamente.

Em **Agenda compartilhada**, publique somente informações comuns da sala. Cada responsável pode confirmar um item e copiá-lo para o dia escolar do próprio filho. A cópia mantém a disciplina quando houver uma matéria com o mesmo nome naquela matrícula. Frequência, fotos, observações e demais dados individuais nunca são compartilhados.

O administrador pode vincular uma conta de professor particular às turmas em **Usuários**. O professor publica nas turmas vinculadas, com identificação da origem. Responsáveis podem sinalizar divergências, e o administrador pode resolvê-las. O autor ou administrador pode editar o item; cópias já feitas não são alteradas. Os demais responsáveis ativos da turma recebem avisos internos para novos itens e alterações, visíveis na própria agenda compartilhada.

## Privacidade

O banco em `data/gestor.db` fica no computador que executa o serviço, sem criptografia própria. Proteja o disco e as cópias de segurança. Para fazer backup, pare a aplicação e copie a pasta data inteira. Para restaurar, use a cópia com o serviço parado. Nunca publique senhas, bancos, fotos ou dados reais de crianças em commits, Issues ou anexos.

## Acompanhamento e BNCC

Na página inicial, selecione a criança para consultar pendências, provas, matérias, disciplinas e períodos avaliativos. As matérias são conteúdos dentro de cada disciplina. O registro de aprendizado é feito pela família e não é inferido da conclusão de uma tarefa. As contagens por período usam os eventos registrados a partir da instalação desta versão; registros anteriores não possuem data de conclusão recuperável automaticamente.

A família pode publicar apenas o nome de uma matéria no catálogo da turma, que fica disponível para matrículas ativas da mesma turma, turno e disciplina. Observações, dificuldades, vínculos com tarefas e progresso são individuais. As disciplinas são comparadas pelo nome cadastrado; turmas precisam estar vinculadas no sistema.

A biblioteca incorpora 1.721 habilidades, 129 competências e 979 registros de estrutura curricular, extraídos da edição `dados-2026.08` do projeto [BNCC Dados](https://github.com/bncc-dev/bncc-dados), mantido pela Profy Tecnologias Educacionais Ltda. Os dados são distribuídos sob [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.pt-br). O índice é adaptado do banco SQLite distribuído pelo projeto e preserva o localizador fornecido para cada registro; consulte a [BNCC oficial do MEC](https://basenacionalcomum.mec.gov.br/) e a programação da escola. As habilidades de computação são identificadas como complemento de 2022. Para reconstruir o índice com o banco de origem nomeado `bncc-fonte.sqlite`, execute `python scripts/extrair_bncc.py`.

Ao cadastrar uma matéria, digite um assunto ou código no campo opcional da BNCC e selecione a habilidade desejada nos resultados. Depois do cadastro, o link na própria matéria permite pesquisar e associar outras habilidades. Os resultados são sugestões: confirme a correspondência com a programação da escola.

O arquivo `bncc-habilidades.json` é incorporado ao executável: uma instalação nova já tem acesso à biblioteca, sem importar dados no SQLite. Atualizar a biblioteca exige gerar novamente o arquivo e recompilar; não é uma sincronização automática com o MEC.

## Integração da agenda

Em **Cadastros → Cursos**, o administrador cadastra cursos por escola e pode vinculá-los às matrículas. Matrículas antigas permanecem sem curso até que alguém faça essa vinculação. Em **Calendário letivo**, o administrador cadastra datas gerais da escola e datas específicas do curso; as do curso prevalecem sobre as da escola. O responsável pode registrar compromissos e ausências individuais para suas matrículas, sem alterar o calendário de outras crianças nem o prazo escolar. Exceções letivas individuais cadastradas na versão anterior são preservadas e continuam prevalecendo sobre o curso. Sem registro, a data fica não informada: não se presume aula nem presença. A grade semanal pula datas não letivas cadastradas; uma aula extra específica cadastrada prevalece. Datas letivas não criam automaticamente uma aula ou frequência.

Uma conta de responsável pode abrir **Integrações**, criar uma chave e copiá-la no momento da criação. A chave só é armazenada como resumo e não pode ser exibida novamente. Cada chave respeita os filhos autorizados da conta; ao revogá-la, alterar a conta ou desativá-la, ela deixa de funcionar. Use HTTPS e guarde a chave como uma senha. O administrador precisa criar e vincular uma conta de responsável antes de usar essa integração.

Envie a chave no cabeçalho `Authorization: Bearer <chave>`. `GET /api/contexto` lista os dias escolares e disciplinas autorizados (até 2.000 combinações), e `GET /api/agenda` lista até 500 itens autorizados. `POST /api/agenda` recebe JSON; os campos obrigatórios são `dia_id`, `tipo` e `titulo`, além de `disciplina_id`, `detalhes`, `data` e `hora` opcionais. A data usa `AAAA-MM-DD`, e a hora usa `HH:MM`. Os tipos são os mesmos do formulário da agenda.

Quando o dia ainda não existir, envie `matricula_id` e `data_registro` no lugar de `dia_id`, por exemplo `{"matricula_id":1,"data_registro":"2027-02-01","tipo":"Outro","titulo":"Item para revisao"}`. A data de registro é diferente de `data`, que é o prazo. A API somente cria a proposta; ao aprová-la, a matrícula e a disciplina são verificadas novamente e o registro do dia é criado ou reutilizado na mesma transação, com frequência não informada. Ao descartar, nenhum dia é criado. A consulta de contexto inclui matrículas sem dia (`dia_id` zero e data vazia), respeitando os vínculos da conta.

```json
{"dia_id": 1, "disciplina_id": 1, "tipo": "Lição de casa", "titulo": "Exercícios", "detalhes": "Página 12", "data": "2027-03-10"}
```

O envio cria uma proposta, não uma tarefa definitiva. O responsável deve conferir os dados em **Integrações** e confirmar ou descartar cada proposta. A integração não recebe imagens nem faz OCR; a interpretação é responsabilidade do serviço externo. Não envie informações da criança para terceiros sem avaliar o serviço escolhido. A API não oferece atualização ou exclusão de itens e, nesta versão, não deduplica reenvios de propostas.

A [preparação para MCP](docs/integracao-mcp.md) descreve os serviços internos e os trabalhos necessários antes de disponibilizar ferramentas. Nenhum servidor MCP é ativado por esta versão.

## Notificações push

As notificações por push exigem endereço HTTPS público, navegador compatível e consentimento no dispositivo. Elas mostram criança, disciplina quando houver e aviso da tarefa; esse conteúdo pode aparecer na tela bloqueada. Ao tocar, o sistema abre a tarefa e solicita login quando necessário. Configure o proxy HTTPS e mantenha o processo Go em execução. Gere uma única vez um par de chaves com `go run . --gerar-chaves-push`, guarde a chave privada em local seguro e configure no processo as variáveis `GESTOR_PUSH_PUBLICA`, `GESTOR_PUSH_PRIVADA` e `GESTOR_PUSH_CONTATO`, esta última no formato `mailto:email@dominio`. Não compartilhe nem publique a chave privada. Preserve o mesmo par após reinícios; se for trocado, os dispositivos precisarão reativar o push.

Em **Planejamento de estudos**, cada responsável pode ativar ou desativar o push no próprio dispositivo. Avisos lidos ou sem acesso vigente não geram novos envios; falhas temporárias são tentadas novamente. O e-mail continua com sua configuração separada. No iPhone, verifique o suporte da versão do sistema e, quando exigido, adicione o site à tela de início antes de ativar as notificações.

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

## Períodos avaliativos e data de referência

Em **Acompanhamento**, cadastre um período com nome, matrícula, início e fim. Depois, edite-o para selecionar uma ou mais disciplinas da mesma matrícula. Se nenhuma estiver selecionada, o período abrange todas as disciplinas. Os bimestres anteriores permanecem disponíveis com suas datas e inicialmente abrangem todas as disciplinas. As contagens do resumo respeitam os vínculos de disciplinas.

Em **Cadastros → Data de referência**, o administrador pode definir uma data geral e criar famílias, vinculando crianças e responsáveis. O vínculo familiar não concede acesso às crianças: configure-o separadamente nos usuários. O administrador ou um responsável vinculado pode escolher uma data própria para a família; sem data própria prevalece a geral. Sem configuração, usa-se a data real. A data escolhida avança com o calendário real e afeta planejamento, registros e avisos automáticos, inclusive envio de e-mail e push. Sessões e controles técnicos usam a hora real. Voltar à data real ou geral não desfaz registros ou mensagens já gerados. Uma criança só pode pertencer a uma família.

### API de períodos

Em **Integrações**, um responsável pode criar uma chave escolhendo a finalidade **Períodos avaliativos**. As chaves anteriores de agenda não têm acesso a esses endpoints. Use sempre HTTPS e envie `Authorization: Bearer <chave>`.

- `GET /api/periodos/contexto` retorna crianças, matrículas e disciplinas autorizadas.
- `GET /api/periodos?crianca_id=1` lista até 1.000 períodos da criança autorizada e os IDs das disciplinas.
- `POST /api/periodos` cria ou atualiza um período. Exemplo: `{"crianca_id":1,"matricula_id":1,"nome":"1º período","inicio":"2026-02-01","fim":"2026-04-30","disciplina_ids":[1,2]}`. Para editar, inclua `id` e todos os demais campos. Para aplicar a todas as disciplinas, envie `"disciplina_ids":[]`. Se omitir `disciplina_ids` numa edição, os vínculos existentes são mantidos. A gravação é imediata e sujeita às permissões do responsável.
