# Preparação para uma futura integração MCP

O sistema ainda não publica um servidor MCP. As funções de serviço são internas e não constituem uma API pública estável.

## Serviços extraídos

- Agenda: validação e gravação comuns à tela, à confirmação de propostas e às tarefas de comunicados.
- Planejamento e acompanhamento: comandos de rotina, progresso, períodos avaliativos e matérias são processados por serviços que verificam a conta e a criança. O cálculo de distribuição já é independente da tela.
- Comunicados: criação, atualização com histórico e geração de tarefa verificam o vínculo e o público no serviço.
- Agenda compartilhada: criação, edição, confirmação, sinalização e cópia verificam a turma e as permissões no serviço.
- Contas: validação, vínculos e gravação são executados por serviço exclusivo para administrador.
- Fotos da agenda: validação do arquivo e gravação em lote ficam em serviço administrativo.
- Avisos: leitura e marcação verificam a conta e os vínculos no serviço.
- BNCC: a pesquisa é independente da tela; a consulta das matérias de uma criança verifica o acesso.
- Cadastros administrativos: gravação, validação de horários e exclusão confirmada passam por serviço autorizado.
- Consultas de cadastros, contas, agenda, planejamento, painel, turma, comunicados e fotos passam por serviços que recebem uma identidade e verificam o acesso aplicável.
- Imagens de comunicados e gestão de chaves e propostas usam serviços próprios; o envio e a exibição continuam sendo feitos pelas telas existentes.

Os contratos internos `serviceV1` oferecem modelos tipados para consultas e comandos dos cadastros, agenda, planejamento, matérias, BNCC, avisos, comunicados, anexos, turma, contas, integração e inscrições push. Incluem detalhes de comunicados, tarefas e referências de matérias, catálogo, regras de estudo e configurações de avisos. As listas por identificador aceitam cursor e têm limite de 100 registros; as regras de estudo por data têm limites próprios. Esses contratos ainda ficam no pacote principal e não são uma API pública nem um esquema JSON garantido. Algumas regras existentes continuam recebendo `commandFields`; os adaptadores internos convertem os comandos e reutilizam as validações existentes.

O principal interno é obtido de sessão ou chave existentes e revalidado em cada chamada. As chaves atuais continuam restritas à consulta de contexto e agenda e ao envio de propostas; não ganham acesso aos demais módulos. Na API atual da agenda, a chave e os vínculos são verificados na mesma transação da operação. O envio de proposta não dispensa revisão do responsável.

## Autorização obrigatória

Uma futura integração deve autenticar cada chamada e obter a identidade a partir de credencial validada no servidor. Jamais aceite o perfil, o identificador de administrador ou os vínculos enviados pela IA como prova de identidade. Mantenha as restrições de acesso à criança, à matrícula e à turma, revalide contas desativadas ou alteradas, use canais seguros e tenha meios de revogar credenciais. Identidades de administrador exigem controles próprios.

As ferramentas devem ter permissões mínimas e separar consulta de escrita. Operações geradas a partir de imagens continuam como propostas para revisão humana. Não envie imagens, senhas, notas privadas ou dados das crianças a serviços externos sem escolha e autorização adequadas.

## Trabalho ainda necessário

Os contratos V1 são uma base interna para os módulos, não uma API publicada. Parte dos serviços usados pelas páginas ainda usa estruturas compartilhadas com as telas. Não exponha diretamente funções que recebem `identity`: um adaptador deve usar um principal validado e contratos específicos. A separação ainda não é uma biblioteca Go independente.

Antes de expor novas operações, defina esquemas JSON e política de erros, compatibilidade, limites e paginação para cada resposta, além de testes de isolamento no transporte escolhido. A gestão de contas, chaves e propostas aceita apenas sessão; a criação de chave e alterações sensíveis exigem confirmação no contrato. O booleano de confirmação não comprova, por si, uma decisão humana: o futuro adaptador precisa implementar essa confirmação de forma confiável e não deve aceitá-la diretamente de uma IA. Nunca conceda permissões extras aos tokens existentes implicitamente. As validações realizadas não são uma auditoria de segurança independente.

Antes de ativar um servidor MCP, defina operações e escopos, isolamento por família, confirmação para escrita, rastreabilidade sem registrar segredos, limites de uso e testes de autorização direta e entre famílias. Revise transações e condições de concorrência para revogação de acesso. Esta preparação não representa uma validação de segurança ou implantação do MCP.
