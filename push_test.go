package main

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/golang-jwt/jwt/v5"
)

type fakePushTransport struct{ calls int }

func (f *fakePushTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.Method != http.MethodPost || r.URL.Hostname() != "fcm.googleapis.com" || r.Header.Get("Authorization") == "" {
		return nil, io.ErrUnexpectedEOF
	}
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "vapid t="), ", ")
	claims := jwt.MapClaims{}
	if len(parts) != 2 {
		return nil, io.ErrUnexpectedEOF
	}
	if _, _, err := jwt.NewParser().ParseUnverified(parts[0], claims); err != nil || claims["sub"] != "mailto:teste@example.com" {
		return nil, io.ErrUnexpectedEOF
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 || strings.Contains(string(body), "Exercícios") || strings.Contains(string(body), "Matemática") {
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: 201, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

func TestPushMontaRequisicaoCriptografada(t *testing.T) {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	_, deviceKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	transport := &fakePushTransport{}
	client := &http.Client{Transport: transport, Timeout: time.Second}
	sub := webpush.Subscription{Endpoint: "https://fcm.googleapis.com/fcm/send/teste", Keys: webpush.Keys{P256dh: deviceKey, Auth: base64.RawURLEncoding.EncodeToString(make([]byte, 16))}}
	message := taskPushMessage(42, "Ana", "Tarefa atrasada: Exercícios", "Matemática")
	if message.URL != "/tarefa?id=42" || !strings.Contains(message.Body, "Exercícios") || !strings.Contains(message.Body, "Matemática") {
		t.Fatalf("conteúdo do push: %+v", message)
	}
	status, err := deliverPushWithClient(pushConfig{Public: public, Private: private, Contact: "mailto:teste@example.com"}, sub, message, client)
	if err != nil || status != 201 || transport.calls != 1 {
		t.Fatalf("requisição push: %d %d %v", status, transport.calls, err)
	}
}

func TestPushProtegeDestinoEDeduplica(t *testing.T) {
	for _, v := range []struct {
		url     string
		allowed bool
	}{{"https://fcm.googleapis.com/fcm/send/teste", true}, {"https://updates.push.services.mozilla.com/wpush/v2/teste", true}, {"https://web.push.apple.com/teste", true}, {"http://fcm.googleapis.com/teste", false}, {"https://fcm.googleapis.com.evil.invalid/teste", false}, {"https://127.0.0.1/teste", false}, {"https://fcm.googleapis.com:443/teste", false}} {
		if validPushEndpoint(v.url) != v.allowed {
			t.Fatalf("destino %s", v.url)
		}
	}
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GESTOR_PUSH_PRIVADA", private)
	t.Setenv("GESTOR_PUSH_PUBLICA", public)
	t.Setenv("GESTOR_PUSH_CONTATO", "mailto:teste@example.com")
	a, err := openApp(t.TempDir()+"/db", "senha-teste-12345")
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	_, err = a.db.Exec(`INSERT INTO filhos(nome) VALUES('Ana'); INSERT INTO escolas(nome) VALUES('E'); INSERT INTO anos(ano) VALUES('2027'); INSERT INTO matriculas(filho,escola,letivo,nivel,turma,inicio,estado) VALUES(1,1,1,'5','A','2027-01-01','Ativa'); INSERT INTO dias(matricula,data) VALUES(1,'2027-01-01'); INSERT INTO agenda(matricula,dia_id,tipo,titulo,detalhes,data,hora,estado) VALUES(1,1,'Lição de casa','Teste','','2027-02-01','','Pendente'); INSERT INTO usuarios(login,perfil,salt,senha,ativo) VALUES('pai','Responsável','s',x'00',1); INSERT INTO acessos(usuario,filho) VALUES(1,1); INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(1,1,1,'prazo:2027-02-01','Aviso','2027-01-01T00:00:00Z');`)
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["pai"] = session{User: identity{ID: 1, Version: 1, Role: "Responsável"}, Expires: time.Now().Add(time.Hour)}
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 65))
	auth := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	form := url.Values{"acao": {"registrar"}, "endpoint": {"https://fcm.googleapis.com/fcm/send/teste"}, "p256dh": {key}, "auth": {auth}}
	r := httptest.NewRequest(http.MethodPost, "/push", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "sessao", Value: "pai"})
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatalf("registro: %d %s", w.Code, w.Body.String())
	}
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	count := 0
	send := func(s webpush.Subscription, message pushMessage) (int, error) {
		count++
		if message.URL != "/tarefa?id=1" || !strings.Contains(message.Body, "Ana") || !strings.Contains(message.Body, "Aviso") {
			t.Fatalf("dados do aviso: %+v", message)
		}
		if s.Endpoint != form.Get("endpoint") {
			t.Fatal("destino incorreto")
		}
		return 201, nil
	}
	if err = a.sendPendingPush(now, send); err != nil || count != 1 {
		t.Fatalf("primeiro push: %d %v", count, err)
	}
	if err = a.sendPendingPush(now.Add(time.Hour), send); err != nil || count != 1 {
		t.Fatalf("push duplicado: %d %v", count, err)
	}
	if _, err = a.db.Exec(`UPDATE estudo_push_entregas SET enviado=''; UPDATE estudo_avisos SET lido_em='2027-01-02T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	if err = a.sendPendingPush(now.Add(2*time.Hour), send); err != nil || count != 1 {
		t.Fatalf("enviou aviso lido: %d %v", count, err)
	}
	if _, err = a.db.Exec(`UPDATE estudo_avisos SET lido_em=''; DELETE FROM acessos WHERE usuario=1`); err != nil {
		t.Fatal(err)
	}
	if err = a.sendPendingPush(now.Add(3*time.Hour), send); err != nil || count != 1 {
		t.Fatalf("enviou após remoção de acesso: %d %v", count, err)
	}
}
