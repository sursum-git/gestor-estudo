package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestEnvioSMTPComStartTLS(t *testing.T) {
	t.Run("aviso de prazo", func(t *testing.T) { testarEnvioSMTP(t, false, false) })
	t.Run("aviso de atraso", func(t *testing.T) { testarEnvioSMTP(t, true, true) })
	t.Run("disciplina sem aula", func(t *testing.T) { testarEnvioSMTP(t, false, true) })
}
func testarEnvioSMTP(t *testing.T, overdue, withSubject bool) {
	t.Helper()
	certServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer certServer.Close()
	roots := x509.NewCertPool()
	roots.AddCert(certServer.Certificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	messages := make(chan string, 1)
	errors := make(chan error, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			errors <- e
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		if _, e = fmt.Fprint(conn, "220 localhost ESMTP\r\n"); e != nil {
			errors <- e
			return
		}
		line, e := reader.ReadString('\n')
		if e != nil || !strings.HasPrefix(line, "EHLO ") {
			errors <- fmt.Errorf("EHLO inicial: %q %v", line, e)
			return
		}
		fmt.Fprint(conn, "250-localhost\r\n250 STARTTLS\r\n")
		line, e = reader.ReadString('\n')
		if e != nil || !strings.HasPrefix(line, "STARTTLS") {
			errors <- fmt.Errorf("STARTTLS: %q %v", line, e)
			return
		}
		fmt.Fprint(conn, "220 Ready\r\n")
		secure := tls.Server(conn, &tls.Config{Certificates: certServer.TLS.Certificates, MinVersion: tls.VersionTLS12})
		if e = secure.Handshake(); e != nil {
			errors <- e
			return
		}
		reader = bufio.NewReader(secure)
		for {
			line, e = reader.ReadString('\n')
			if e != nil {
				errors <- e
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO "):
				fmt.Fprint(secure, "250 localhost\r\n")
			case strings.HasPrefix(line, "MAIL FROM:"), strings.HasPrefix(line, "RCPT TO:"):
				fmt.Fprint(secure, "250 OK\r\n")
			case strings.HasPrefix(line, "DATA"):
				fmt.Fprint(secure, "354 End data\r\n")
				var message strings.Builder
				for {
					line, e = reader.ReadString('\n')
					if e != nil {
						errors <- e
						return
					}
					if line == ".\r\n" {
						break
					}
					message.WriteString(line)
				}
				messages <- message.String()
				fmt.Fprint(secure, "250 Queued\r\n")
			case strings.HasPrefix(line, "QUIT"):
				fmt.Fprint(secure, "221 Bye\r\n")
				return
			default:
				errors <- fmt.Errorf("comando inesperado: %q", line)
				return
			}
		}
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	config := smtpConfig{Host: host, Port: port, From: "estudos@example.com"}
	notice := "Hoje: Matemática (30 min)"
	if overdue {
		notice = "Tarefa atrasada: Matemática (prazo 14/05/2027)"
	}
	content := studyMailContent{Child: "João\nSilva", Text: notice, Overdue: overdue, Link: "https://estudos.example.com/tarefa?id=42"}
	if withSubject {
		content.Subject = "Matemática"
	}
	if overdue {
		content.NextLesson = "17/05/2027 às 09:00 até 10:00. Confira feriados e alterações de programação."
	}
	if err = sendStudyMailTLS(config, "familia@example.com", &tls.Config{ServerName: host, RootCAs: roots, MinVersion: tls.VersionTLS12}, content); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-messages:
		expected := "Subject: Lembrete de estudos pendente"
		if overdue {
			expected = "Subject: Tarefa de estudos atrasada"
		}
		if !strings.Contains(message, "To: familia@example.com") || !strings.Contains(message, expected) {
			t.Fatalf("conteúdo inesperado: %s", message)
		}
		parsed, e := mail.ReadMessage(strings.NewReader(message))
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(quotedprintable.NewReader(parsed.Body))
		if e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(string(body), "Criança: João Silva") || !strings.Contains(string(body), "Aviso: "+notice) {
			t.Fatalf("dados da tarefa ausentes: %s", body)
		}
		if !strings.Contains(string(body), "Abrir tarefa: https://estudos.example.com/tarefa?id=42") {
			t.Fatalf("link da tarefa ausente: %s", body)
		}
		if overdue && (!strings.Contains(string(body), "Disciplina: Matemática") || !strings.Contains(string(body), "Próxima aula: 17/05/2027 às 09:00 até 10:00")) {
			t.Fatalf("disciplina ou aula ausente: %s", body)
		}
		if withSubject && !overdue && !strings.Contains(string(body), "Próxima aula: não há aula disponível na grade ou no período da matrícula.") {
			t.Fatalf("ausência de grade não foi informada: %s", body)
		}
		if !withSubject && (strings.Contains(string(body), "Disciplina:") || strings.Contains(string(body), "Próxima aula:")) {
			t.Fatalf("campos sem disciplina não devem aparecer: %s", body)
		}

	case err := <-errors:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("servidor SMTP de teste não recebeu a mensagem")
	}
}
