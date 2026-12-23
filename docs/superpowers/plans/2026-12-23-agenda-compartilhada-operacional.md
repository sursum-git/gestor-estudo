# Agenda Compartilhada Operacional Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Permitir publicação oficial por professora, moderação por responsáveis e administrador, e notificações internas para a agenda compartilhada.

**Architecture:** A agenda compartilhada continuará isolada da agenda privada. Uma associação explícita liga uma conta de professora a cada turma; itens guardam autoria, revisões e sinalizações. Notificações ficam internas ao sistema, sem e-mail, e são criadas para responsáveis com matrícula ativa na turma.

**Tech Stack:** Go 1.26, SQLite, `net/http`, templates HTML embarcados e testes HTTP com `httptest`.

**Spec:** Solicitação do usuário nesta conversa em 23/12/2026: concluir os itens restantes, exceto OCR; professora pode publicar, pais podem copiar e divergir, e itens novos ou alterados devem notificar.

## Global Constraints

- Não enviar e-mail, SMS ou dados escolares a serviços externos.
- Compartilhar somente itens gerais de turma; fotos, frequência, observações e dados de alunos continuam privados.
- Só matrícula ativa concede acesso à turma.
- Não fazer merge em `main` sem confirmação explícita, pois o workflow pode implantar na Oracle quando `OCI_DEPLOY=true`.
- Todo comportamento novo deve seguir TDD e usar `go test ./...` com CGO e GCC.

## Review Focus

- Professora só consegue publicar nas turmas às quais o administrador a vinculou.
- Responsável sem matrícula ativa não vê, copia, confirma nem sinaliza item da turma.
- Uma edição preserva a autoria e gera aviso de alteração, sem substituir a cópia privada já criada.
- Sinalizações não expõem dados privados de uma criança ao grupo.
- Cada destinatário recebe uma notificação por evento e consegue marcá-la como lida.

---

### Task 1: Vincular professoras às turmas

**Files:**
- Modify: `access.go`, `access.html`, `shared_agenda.go`, `shared_agenda_test.go`

**Interfaces:**
- Produces: tabela `turma_professor(usuario, turma)` e função `sharedClasses(identity) ([]row, error)` estendida para `Professor particular` vinculado.

- [ ] Escrever teste HTTP em `shared_agenda_test.go` que cria uma conta de professora, associa a Turma A e exige publicação permitida na Turma A e 404 na Turma B.
- [ ] Rodar o teste e confirmar falha por ausência de vínculo de turma para professora.
- [ ] Migrar SQLite, adicionar seleção de turmas ao formulário de usuários quando o perfil for `Professor particular`, persistir os vínculos e permitir publicação apenas nas turmas selecionadas.
- [ ] Rodar o teste e confirmar sucesso.
- [ ] Commitar a entrega isolada.

### Task 2: Moderar itens compartilhados

**Files:**
- Modify: `shared_agenda.go`, `shared.html`, `shared_agenda_test.go`

**Interfaces:**
- Produces: revisão de item por autor/admin e tabela `agenda_turma_sinalizacoes(item, usuario, motivo, estado, resolvida_por)`.

- [ ] Escrever testes HTTP: autor edita o próprio item; outro responsável recebe 403 ao editar; responsável cria uma sinalização; administrador resolve a sinalização.
- [ ] Rodar os testes e confirmar falhas nos três comportamentos.
- [ ] Implementar edição/exclusão para autor ou administrador, sinalização com motivo limitado e resolução administrativa; não alterar cópias privadas existentes.
- [ ] Rodar os testes e confirmar sucesso.
- [ ] Commitar a entrega isolada.

### Task 3: Notificações internas

**Files:**
- Create: `notifications.go`, `notifications.html`, `notifications_test.go`
- Modify: `main.go`, `access.html`, `shared_agenda.go`

**Interfaces:**
- Produces: tabela `notificacoes(usuario, tipo, titulo, detalhe, url, criada_em, lida_em)` e rota `/notificacoes` para leitura e marcação como lida.

- [ ] Escrever teste HTTP que publica e edita item da Turma A, verifica uma notificação para outro responsável ativo da Turma A e nenhuma para conta fora da turma.
- [ ] Rodar o teste e confirmar falha porque não há caixa de notificações.
- [ ] Implementar criação transacional de notificações para responsáveis ativos da turma, listagem autenticada e marcação individual como lida; não criar notificações externas.
- [ ] Rodar o teste e confirmar sucesso.
- [ ] Commitar a entrega isolada.

### Task 4: Revisão, validação e integração controlada

**Files:**
- Modify: `README.md`
- Test: `shared_agenda_test.go`, `notifications_test.go`

**Interfaces:**
- Consumes: vínculos de professora, moderação e notificações concluídos nas tarefas anteriores.

- [ ] Adicionar ao README o fluxo de professora, divergência e notificações internas.
- [ ] Rodar `go test ./...` e `go vet ./...` com CGO/GCC; conferir `git diff --check`.
- [ ] Abrir PR em rascunho encadeado ao PR #8 e registrar evidências.
- [ ] Solicitar autorização específica antes de promover/mesclar PRs em `main`.

## Self-Review

- Cobertura: professora, moderação e notificações correspondem aos itens funcionais pendentes; OCR foi excluído conforme solicitado.
- Limites: cadastro real não será inventado; ele exige os dados e a autorização do responsável. Os testes usam contas efêmeras.
- Integração: merge foi separado porque o workflow em `main` pode acionar publicação na Oracle.
