package main

import (
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const integrationSchema = `
CREATE TABLE IF NOT EXISTS integracao_tokens(id INTEGER PRIMARY KEY, usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, versao INTEGER NOT NULL, nome TEXT NOT NULL, hash BLOB NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS integracao_propostas(id INTEGER PRIMARY KEY, usuario INTEGER NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, dia INTEGER REFERENCES dias(id), matricula INTEGER REFERENCES matriculas(id), data_registro TEXT, dados TEXT NOT NULL, situacao TEXT NOT NULL DEFAULT 'Pendente', agenda INTEGER REFERENCES agenda(id), criado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);`

type propostaAgenda struct {
	Dia          int    `json:"dia_id"`
	Matricula    int    `json:"matricula_id,omitempty"`
	DataRegistro string `json:"data_registro,omitempty"`
	Disciplina   int    `json:"disciplina_id"`
	Tipo         string `json:"tipo"`
	Titulo       string `json:"titulo"`
	Detalhes     string `json:"detalhes"`
	Data         string `json:"data"`
	Hora         string `json:"hora"`
}

func (p propostaAgenda) values() map[string]string {
	subject := ""
	if p.Disciplina != 0 {
		subject = strconv.Itoa(p.Disciplina)
	}
	return map[string]string{"dia_id": strconv.Itoa(p.Dia), "materia": subject, "tipo": strings.TrimSpace(p.Tipo), "titulo": strings.TrimSpace(p.Titulo), "detalhes": strings.TrimSpace(p.Detalhes), "data": p.Data, "hora": p.Hora, "estado": "Pendente"}
}

func (a *app) tokenPrincipal(r *http.Request) (*servicePrincipal, error) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || parts[0] != "Bearer" || len(parts[1]) > 128 {
		return nil, missingService()
	}
	return a.principalFromToken(parts[1])
}
func jsonReply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func apiError(w http.ResponseWriter, status int, message string) {
	jsonReply(w, status, map[string]string{"erro": message})
}

func apiServiceError(w http.ResponseWriter, err error) {
	var business *serviceError
	if errors.As(err, &business) {
		apiError(w, business.code, business.message)
		return
	}
	apiError(w, 500, "Não foi possível processar a solicitação.")
}

func (a *app) agendaAPI(w http.ResponseWriter, r *http.Request) {
	principal, err := a.tokenPrincipal(r)
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		apiError(w, 401, "Token inválido ou revogado.")
		return
	}
	if r.URL.Path == "/api/contexto" && r.Method == "GET" {
		items, err := integrationTransaction(a, principal, "agenda.contexto", listAPIContextDB)
		if err != nil {
			apiServiceError(w, err)
			return
		}
		jsonReply(w, 200, items)
		return
	}
	if r.URL.Path == "/api/agenda" && r.Method == "GET" {
		items, err := integrationTransaction(a, principal, "agenda.listar", listAPIAgendaDB)
		if err != nil {
			apiServiceError(w, err)
			return
		}
		jsonReply(w, 200, items)
		return
	}
	if r.URL.Path != "/api/agenda" || r.Method != "POST" {
		apiError(w, 405, "Método inválido.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var p propostaAgenda
	if err := dec.Decode(&p); err != nil {
		apiError(w, 400, "JSON inválido.")
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		apiError(w, 400, "JSON inválido.")
		return
	}
	id, err := integrationTransaction(a, principal, "agenda.propor", func(db recordDB, u identity) (int64, error) {
		return submitAgendaProposalDB(db, u, p)
	})
	if err != nil {
		apiServiceError(w, err)
		return
	}
	jsonReply(w, 201, map[string]any{"id": id, "situacao": "Pendente de revisão"})
}

type integrationView struct {
	Token, Error string
	Tokens       []integrationToken
	Proposals    []integrationProposal
}

var integrationTemplate = template.Must(template.New("integracoes").Parse(`<!doctype html><html lang="pt-br"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Integrações</title><link rel="stylesheet" href="/style.css"><script src="/interface.js"></script></head><body><main class="planning"><h1>Integrações</h1><p><a href="/">Voltar ao início</a></p>{{if .Error}}<p>{{.Error}}</p>{{end}}{{if .Token}}<section class="box"><h2>Chave criada</h2><p>Copie agora. Ela não será exibida novamente.</p><code>{{.Token}}</code></section>{{end}}<section class="box"><h2>Chaves</h2><form method="post"><input type="hidden" name="acao" value="criar"><label>Nome da integração <input name="nome" required maxlength="80"></label><label>Finalidade <select name="escopo"><option value="agenda">Agenda</option><option value="periodos">Períodos avaliativos</option></select></label><button>Criar chave</button></form>{{range .Tokens}}<form method="post"><input type="hidden" name="acao" value="revogar"><input type="hidden" name="id" value="{{.ID}}">{{.Name}} · {{.Scope}} <button>Revogar</button></form>{{else}}<p>Nenhuma chave cadastrada.</p>{{end}}</section><section class="box"><h2>Itens para revisão</h2>{{range .Proposals}}<article class="box"><p><strong>{{.Title}}</strong> · {{.Kind}} · {{.Child}} · {{.Day}}</p><p>Disciplina: {{.Subject}} · prazo: {{.Deadline}} {{.Time}}</p><p>{{.Details}}</p><form method="post"><input type="hidden" name="id" value="{{.ID}}"><button name="acao" value="aprovar">Confirmar item</button><button name="acao" value="rejeitar">Descartar proposta</button></form></article>{{else}}<p>Nenhuma proposta pendente.</p>{{end}}</section></main></body></html>`))

func (a *app) integrations(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID == 0 || u.Role != "Responsável" {
		http.Error(w, "Disponível para responsáveis.", 403)
		return
	}
	v := integrationView{}
	if r.Method == "POST" {
		var err error
		switch r.FormValue("acao") {
		case "criar":
			v.Token, err = a.createScopedIntegrationToken(u, r.FormValue("nome"), r.FormValue("escopo"))
		case "revogar":
			err = a.revokeIntegrationToken(u, r.FormValue("id"))
		case "rejeitar":
			err = a.rejectIntegrationProposal(u, r.FormValue("id"))
		case "aprovar":
			v.Error, err = a.approveProposal(u, r.FormValue("id"))
		default:
			err = invalidService("Ação inválida.")
		}
		if err != nil {
			var business *serviceError
			if errors.As(err, &business) && business.code == 400 {
				v.Error = business.message
			} else {
				respondServiceError(w, r, err)
				return
			}
		}
	}
	var err error
	v.Tokens, err = a.listIntegrationTokens(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Proposals, err = a.listIntegrationProposals(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = integrationTemplate.Execute(w, v)
}
