package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

//go:embed push-worker.js
var pushWorkerJS []byte

const pushSchema = `
CREATE TABLE IF NOT EXISTS estudo_push_dispositivos(id INTEGER PRIMARY KEY, usuario INTEGER NOT NULL, endpoint TEXT NOT NULL UNIQUE, p256dh TEXT NOT NULL, auth TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS estudo_push_entregas(dispositivo INTEGER NOT NULL REFERENCES estudo_push_dispositivos(id) ON DELETE CASCADE, aviso INTEGER NOT NULL REFERENCES estudo_avisos(id) ON DELETE CASCADE, tentativa TEXT NOT NULL DEFAULT '', enviado TEXT NOT NULL DEFAULT '', PRIMARY KEY(dispositivo,aviso));
`

type pushConfig struct{ Public, Private, Contact string }

func readPushConfig() pushConfig {
	return pushConfig{os.Getenv("GESTOR_PUSH_PUBLICA"), os.Getenv("GESTOR_PUSH_PRIVADA"), os.Getenv("GESTOR_PUSH_CONTATO")}
}
func (c pushConfig) configured() bool {
	pub, e1 := base64.RawURLEncoding.DecodeString(c.Public)
	priv, e2 := base64.RawURLEncoding.DecodeString(c.Private)
	return e1 == nil && e2 == nil && len(pub) == 65 && len(priv) == 32 && strings.HasPrefix(c.Contact, "mailto:") && len(c.Contact) < 256 && !strings.ContainsAny(c.Contact, "\r\n")
}

// Somente serviços conhecidos de push; impede que uma inscrição provoque requisições a redes internas.
func validPushEndpoint(raw string) bool {
	if len(raw) > 2048 {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "fcm.googleapis.com" || h == "updates.push.services.mozilla.com" || h == "web.push.apple.com" || strings.HasSuffix(h, ".push.apple.com")
}

func (a *app) pushEndpoint(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID != 0 && u.Role != "Responsável" {
		http.NotFound(w, r)
		return
	}
	c := readPushConfig()
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"disponivel": c.configured(), "publica": c.Public})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Método inválido", 405)
		return
	}
	err := a.changePushSubscription(u, pushSubscriptionCommand{Action: r.FormValue("acao"), Endpoint: r.FormValue("endpoint"), Key: r.FormValue("p256dh"), Auth: r.FormValue("auth")}, c)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type pushSubscriptionCommand struct{ Action, Endpoint, Key, Auth string }

func (a *app) changePushSubscription(u identity, c pushSubscriptionCommand, config pushConfig) error {
	if !validPushEndpoint(c.Endpoint) {
		return invalidService("Endereço de notificação inválido")
	}
	if c.Action != "remover" {
		if c.Action != "registrar" || !config.configured() {
			return invalidService("Push indisponível")
		}
		key, err := base64.RawURLEncoding.DecodeString(c.Key)
		if err != nil || len(key) != 65 {
			return invalidService("Inscrição inválida")
		}
		auth, err := base64.RawURLEncoding.DecodeString(c.Auth)
		if err != nil || len(auth) != 16 {
			return invalidService("Inscrição inválida")
		}
	}
	a.alertsMu.Lock()
	defer a.alertsMu.Unlock()
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorizeResponsibleDB(tx, u); err != nil {
		return err
	}
	if c.Action == "remover" {
		_, err = tx.Exec(`DELETE FROM estudo_push_dispositivos WHERE usuario=? AND endpoint=?`, u.ID, c.Endpoint)
	} else {
		_, err = tx.Exec(`INSERT INTO estudo_push_dispositivos(usuario,endpoint,p256dh,auth) VALUES(?,?,?,?) ON CONFLICT(endpoint) DO UPDATE SET usuario=excluded.usuario,p256dh=excluded.p256dh,auth=excluded.auth`, u.ID, c.Endpoint, c.Key, c.Auth)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

type pendingPush struct {
	device, alert                int
	endpoint, key, auth, attempt string
}

type pushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

func (a *app) sendPendingPush(now time.Time, send func(webpush.Subscription, pushMessage) (int, error)) error {
	rows, err := a.db.Query(`SELECT d.id,av.id,d.endpoint,d.p256dh,d.auth,coalesce(e.tentativa,'') FROM estudo_push_dispositivos d JOIN estudo_avisos av ON av.usuario=d.usuario LEFT JOIN estudo_push_entregas e ON e.dispositivo=d.id AND e.aviso=av.id WHERE av.ativo=1 AND av.lido_em='' AND coalesce(e.enviado,'')='' AND (coalesce(e.tentativa,'')='' OR e.tentativa<=?) AND (av.usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=av.usuario AND x.filho=av.filho AND u.ativo=1 AND u.perfil='Responsável')) ORDER BY av.id LIMIT 100`, now.Add(-15*time.Minute).UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	var pending []pendingPush
	for rows.Next() {
		var p pendingPush
		if err = rows.Scan(&p.device, &p.alert, &p.endpoint, &p.key, &p.auth, &p.attempt); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range pending {
		if t, e := time.Parse(time.RFC3339, p.attempt); e == nil && now.Before(t.Add(15*time.Minute)) {
			continue
		}
		a.alertsMu.Lock()
		var taskID int
		var child, notice, subject string
		err = a.db.QueryRow(`SELECT i.id,f.nome,av.texto,coalesce(t.nome,'') FROM estudo_push_dispositivos d JOIN estudo_avisos av ON av.usuario=d.usuario JOIN agenda i ON i.id=av.agenda JOIN filhos f ON f.id=av.filho LEFT JOIN materias t ON t.id=i.materia AND t.matricula=i.matricula WHERE d.id=? AND av.id=? AND av.ativo=1 AND av.lido_em='' AND i.estado IN ('Pendente','Em andamento') AND (av.usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=av.usuario AND x.filho=av.filho AND u.ativo=1 AND u.perfil='Responsável'))`, p.device, p.alert).Scan(&taskID, &child, &notice, &subject)
		if err == sql.ErrNoRows {
			a.alertsMu.Unlock()
			continue
		}
		if err != nil {
			a.alertsMu.Unlock()
			return err
		}
		stamp := now.UTC().Format(time.RFC3339)
		_, err = a.db.Exec(`INSERT INTO estudo_push_entregas(dispositivo,aviso,tentativa) VALUES(?,?,?) ON CONFLICT(dispositivo,aviso) DO UPDATE SET tentativa=excluded.tentativa`, p.device, p.alert, stamp)
		if err != nil {
			a.alertsMu.Unlock()
			return err
		}
		message := taskPushMessage(taskID, child, notice, subject)
		status, e := send(webpush.Subscription{Endpoint: p.endpoint, Keys: webpush.Keys{P256dh: p.key, Auth: p.auth}}, message)
		if e == nil && status >= 200 && status < 300 {
			_, err = a.db.Exec(`UPDATE estudo_push_entregas SET enviado=? WHERE dispositivo=? AND aviso=?`, stamp, p.device, p.alert)
		} else if e == nil && (status == 404 || status == 410) {
			_, err = a.db.Exec(`DELETE FROM estudo_push_dispositivos WHERE id=?`, p.device)
		}
		a.alertsMu.Unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

func taskPushMessage(id int, child, notice, subject string) pushMessage {
	parts := []string{strings.Join(strings.Fields(child), " ")}
	if subject = strings.Join(strings.Fields(subject), " "); subject != "" {
		parts = append(parts, subject)
	}
	parts = append(parts, strings.Join(strings.Fields(notice), " "))
	body := []rune(strings.Join(parts, " · "))
	if len(body) > 240 {
		body = append(body[:239], '…')
	}
	return pushMessage{Title: "Gestor de Estudos", Body: string(body), URL: "/tarefa?id=" + strconv.Itoa(id)}
}

func deliverPush(c pushConfig, s webpush.Subscription, message pushMessage) (int, error) {
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return deliverPushWithClient(c, s, message, client)
}

func deliverPushWithClient(c pushConfig, s webpush.Subscription, message pushMessage, client *http.Client) (int, error) {
	if !validPushEndpoint(s.Endpoint) {
		return 0, fmt.Errorf("destino inválido")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payload, err := json.Marshal(message)
	if err != nil {
		return 0, err
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &s, &webpush.Options{HTTPClient: client, Subscriber: strings.TrimPrefix(c.Contact, "mailto:"), VAPIDPublicKey: c.Public, VAPIDPrivateKey: c.Private, TTL: 3600})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
