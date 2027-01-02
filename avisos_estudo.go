package main

import (
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

const alertsSchema = `
CREATE TABLE IF NOT EXISTS estudo_config_aviso(usuario INTEGER PRIMARY KEY, email TEXT NOT NULL DEFAULT '', atraso_min INTEGER NOT NULL DEFAULT 1440 CHECK(atraso_min BETWEEN 1 AND 10080));
CREATE TABLE IF NOT EXISTS estudo_config_tipo(usuario INTEGER NOT NULL, tipo TEXT NOT NULL, atraso_min INTEGER NOT NULL CHECK(atraso_min BETWEEN 1 AND 10080), PRIMARY KEY(usuario,tipo));
CREATE TABLE IF NOT EXISTS estudo_avisos(id INTEGER PRIMARY KEY AUTOINCREMENT, usuario INTEGER NOT NULL, filho INTEGER NOT NULL REFERENCES filhos(id) ON DELETE CASCADE, agenda INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE, evento TEXT NOT NULL, texto TEXT NOT NULL, criado_em TEXT NOT NULL, lido_em TEXT NOT NULL DEFAULT '', enviado_em TEXT NOT NULL DEFAULT '', tentativa_em TEXT NOT NULL DEFAULT '', ativo INTEGER NOT NULL DEFAULT 1, UNIQUE(usuario,agenda,evento));
`

type studyAlert struct {
	ID    int    `json:"id"`
	Text  string `json:"texto"`
	Child string `json:"filho"`
}
type studyMailContent struct {
	Child, Text, Subject, NextLesson, Link string
	Overdue                                bool
}

type smtpConfig struct{ Host, Port, User, Password, From string }

func readSMTPConfig() smtpConfig {
	port := os.Getenv("GESTOR_SMTP_PORTA")
	if port == "" {
		port = "587"
	}
	return smtpConfig{os.Getenv("GESTOR_SMTP_HOST"), port, os.Getenv("GESTOR_SMTP_USUARIO"), os.Getenv("GESTOR_SMTP_SENHA"), os.Getenv("GESTOR_SMTP_REMETENTE")}
}
func (c smtpConfig) configured() bool {
	_, err := mail.ParseAddress(c.From)
	return c.Host != "" && err == nil && !strings.ContainsAny(c.From, "\r\n")
}
func sendStudyMail(c smtpConfig, to string, content studyMailContent) error {
	return sendStudyMailTLS(c, to, &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}, content)
}

func sendStudyMailTLS(c smtpConfig, to string, config *tls.Config, content studyMailContent) error {
	addr, err := mail.ParseAddress(to)
	if err != nil || addr.Address != to || strings.ContainsAny(to, "\r\n") {
		return fmt.Errorf("destinatário inválido")
	}
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(c.Host, c.Port), 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.StartTLS(config); err != nil {
		return err
	}
	if c.User != "" {
		if err = client.Auth(smtp.PlainAuth("", c.User, c.Password, c.Host)); err != nil {
			return err
		}
	}
	if err = client.Mail(from.Address); err != nil {
		return err
	}
	if err = client.Rcpt(addr.Address); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	subject := "Lembrete de estudos pendente"
	if content.Overdue {
		subject = "Tarefa de estudos atrasada"
	}
	_, err = fmt.Fprintf(writer, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", from.Address, addr.Address, subject)
	if err != nil {
		writer.Close()
		return err
	}
	body := quotedprintable.NewWriter(writer)
	child := strings.Join(strings.Fields(content.Child), " ")
	notice := strings.Join(strings.Fields(content.Text), " ")
	subjectName := strings.Join(strings.Fields(content.Subject), " ")
	nextLesson := strings.Join(strings.Fields(content.NextLesson), " ")
	details := ""
	if subjectName != "" {
		details = "Disciplina: " + subjectName + "\r\n"
		if nextLesson != "" {
			details += "Próxima aula: " + nextLesson + "\r\n"
		} else {
			details += "Próxima aula: não há aula disponível na grade ou no período da matrícula.\r\n"
		}
	}
	link := ""
	if content.Link != "" {
		link = "Abrir tarefa: " + content.Link + "\r\n"
	}
	_, err = fmt.Fprintf(body, "Criança: %s\r\nAviso: %s\r\n%s\r\n%sEntre no Gestor de Estudos para consultar e marcar como lido.\r\n", child, notice, details, link)
	if err != nil {
		body.Close()
		writer.Close()
		return err
	}
	if err = body.Close(); err != nil {
		writer.Close()
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// A grade só se repete dentro do período da matrícula e do ano letivo.
type scheduledLesson struct {
	date       time.Time
	start, end string
	extra      bool
}

func (a *app) findNextLesson(subject int, now time.Time, afterDay bool) (scheduledLesson, bool, error) {
	return findNextLessonDB(a.db, subject, now, afterDay)
}

func findNextLessonDB(db recordDB, subject int, now time.Time, afterDay bool) (scheduledLesson, bool, error) {
	var enrollmentStart, enrollmentEnd, yearStart, yearEnd, state string
	var enrollment int
	err := db.QueryRow(`SELECT coalesce(m.inicio,''),coalesce(m.fim,''),coalesce(y.inicio,''),coalesce(y.fim,''),coalesce(m.estado,''),m.id FROM materias t JOIN matriculas m ON m.id=t.matricula JOIN anos y ON y.id=m.letivo WHERE t.id=?`, subject).Scan(&enrollmentStart, &enrollmentEnd, &yearStart, &yearEnd, &state, &enrollment)
	if err == sql.ErrNoRows {
		return scheduledLesson{}, false, nil
	}
	if err != nil {
		return scheduledLesson{}, false, err
	}
	if !afterDay && (state == "Concluída" || state == "Transferida" || state == "Cancelada") {
		return scheduledLesson{}, false, nil
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	anchor := today
	if afterDay {
		anchor = anchor.AddDate(0, 0, 1)
	}
	for _, raw := range []string{enrollmentStart, yearStart} {
		if value, e := time.ParseInLocation(time.DateOnly, raw, now.Location()); e == nil && value.After(anchor) {
			anchor = value
		}
	}
	var endDate time.Time
	for _, raw := range []string{enrollmentEnd, yearEnd} {
		if value, e := time.ParseInLocation(time.DateOnly, raw, now.Location()); e == nil && (endDate.IsZero() || value.Before(endDate)) {
			endDate = value
		}
	}
	if !endDate.IsZero() && anchor.After(endDate) {
		return scheduledLesson{}, false, nil
	}
	var choices []scheduledLesson
	rows, err := db.Query(`SELECT dia,inicio,fim FROM aulas WHERE materia=?`, subject)
	if err != nil {
		return scheduledLesson{}, false, err
	}
	for rows.Next() {
		var day, start, end string
		if err = rows.Scan(&day, &start, &end); err != nil {
			rows.Close()
			return scheduledLesson{}, false, err
		}
		dayIndex := -1
		for i, name := range days {
			if day == name {
				dayIndex = (i + 1) % 7
				break
			}
		}
		if dayIndex < 0 {
			continue
		}
		delta := (dayIndex - int(anchor.Weekday()) + 7) % 7
		date := anchor.AddDate(0, 0, delta)
		if date.Equal(today) && start != "" {
			when, e := time.ParseInLocation("2006-01-02 15:04", date.Format(time.DateOnly)+" "+start, now.Location())
			if e != nil {
				start = ""
			} else if when.Before(now) {
				date = date.AddDate(0, 0, 7)
			}
		}
		choices = append(choices, scheduledLesson{date: date, start: start, end: end})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return scheduledLesson{}, false, err
	}
	// Uma data não letiva suspende a aula semanal. A busca é limitada a dois anos;
	// uma aula extra específica continua sendo uma exceção explícita à grade.
	weekly := choices
	choices = nil
	for _, lesson := range weekly {
		for i := 0; i < 106; i++ {
			if !endDate.IsZero() && lesson.date.After(endDate) {
				break
			}
			status, e := calendarStatusDB(db, enrollment, lesson.date.Format(time.DateOnly))
			if e != nil {
				return scheduledLesson{}, false, e
			}
			if status != "Não letivo" {
				choices = append(choices, lesson)
				break
			}
			lesson.date = lesson.date.AddDate(0, 0, 7)
		}
	}
	rows, err = db.Query(`SELECT data FROM estudo_aulas_extra WHERE materia=? AND data>=? ORDER BY data LIMIT 1`, subject, anchor.Format(time.DateOnly))
	if err != nil {
		return scheduledLesson{}, false, err
	}
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return scheduledLesson{}, false, err
		}
		date, e := time.ParseInLocation(time.DateOnly, raw, now.Location())
		if e == nil && (endDate.IsZero() || !date.After(endDate)) {
			choices = append(choices, scheduledLesson{date: date, extra: true})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return scheduledLesson{}, false, err
	}
	if len(choices) == 0 {
		return scheduledLesson{}, false, nil
	}
	sort.SliceStable(choices, func(i, j int) bool {
		if !choices[i].date.Equal(choices[j].date) {
			return choices[i].date.Before(choices[j].date)
		}
		if choices[i].start == choices[j].start {
			return false
		}
		if choices[i].start == "" {
			return true
		}
		if choices[j].start == "" {
			return false
		}
		return choices[i].start < choices[j].start
	})
	return choices[0], true, nil
}

func (a *app) nextLessonForMail(subject int, now time.Time) (string, error) {
	first, ok, err := a.findNextLesson(subject, now, false)
	if err != nil || !ok {
		return "", err
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	label := first.date.Format("02/01/2006")
	if first.extra {
		label += " (aula extra; horário não informado)"
	} else if first.start == "" {
		label += " (horário não informado)"
	} else {
		label += " às " + first.start
		if first.end != "" {
			label += " até " + first.end
		}
	}
	if first.date.Equal(today) && first.start == "" {
		label += " — confirme se ainda ocorrerá hoje"
	}
	label += ". Confira feriados e alterações de programação."
	return label, nil
}

// Generates stable, per-recipient notices. Earlier delivery acknowledgements never acknowledge a later study day.
func (a *app) createStudyAlerts(now time.Time) error {
	a.referenceMu.Lock()
	defer a.referenceMu.Unlock()
	users, err := a.list(`SELECT id,login FROM usuarios WHERE ativo=1 AND perfil='Responsável'`)
	if err != nil {
		return err
	}
	users = append(users, row{ID: "0"})
	for _, u := range users {
		var children []row
		if u.ID == "0" {
			children, err = a.list("SELECT id,nome FROM filhos")
		} else {
			children, err = a.list("SELECT f.id,f.nome FROM filhos f JOIN acessos x ON x.filho=f.id WHERE x.usuario=?", u.ID)
		}
		if err != nil {
			return err
		}
		for _, child := range children {
			studyNow, _, err := referenceNowDB(a.db, child.ID, now)
			if err != nil {
				return err
			}
			today := studyNow.Format(time.DateOnly)
			p := planningPage{Child: child.ID}
			if err = a.loadPlanning(&p, studyNow); err != nil {
				return err
			}
			expected := map[string]bool{}
			add := func(id, event, text string) error {
				expected[id+"|"+event] = true
				_, e := a.db.Exec(`INSERT INTO estudo_avisos(usuario,filho,agenda,evento,texto,criado_em) VALUES(?,?,?,?,?,?) ON CONFLICT(usuario,agenda,evento) DO UPDATE SET texto=excluded.texto,ativo=1 WHERE estudo_avisos.lido_em=''`, u.ID, child.ID, id, event, text, now.UTC().Format(time.RFC3339))
				return e
			}
			for _, slot := range p.Slots {
				if slot.Date == today {
					for _, entry := range slot.Entries {
						if err = add(entry.ID, "dia:"+today, fmt.Sprintf("Hoje: %s (%d min)", entry.Title, entry.Minutes)); err != nil {
							return err
						}
					}
				}
			}
			for _, task := range p.Reminders {
				deadline := task.Deadline
				if parsed, e := time.Parse(time.DateOnly, deadline); e == nil {
					deadline = parsed.Format("02/01/2006")
				}
				if task.DeadlineTime != "" {
					deadline += " às " + task.DeadlineTime
				}
				event, text := "prazo:"+task.Deadline, fmt.Sprintf("Prazo de %s: %s", task.Title, deadline)
				if task.Overdue {
					event = "atraso:" + task.Deadline + ":" + task.DeadlineTime
					text = fmt.Sprintf("Tarefa atrasada: %s (prazo %s)", task.Title, deadline)
				}
				if err = add(task.ID, event, text); err != nil {
					return err
				}
			}
			current, err := a.list(`SELECT id,CAST(agenda AS TEXT),evento FROM estudo_avisos WHERE usuario=? AND filho=? AND lido_em='' AND ativo=1 AND (evento=? OR evento LIKE 'prazo:%' OR evento LIKE 'atraso:%')`, u.ID, child.ID, "dia:"+today)
			if err != nil {
				return err
			}
			for _, item := range current {
				if !expected[item.Cells[0]+"|"+item.Cells[1]] {
					if _, err = a.db.Exec(`UPDATE estudo_avisos SET ativo=0 WHERE id=? AND lido_em=''`, item.ID); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
func (a *app) pendingStudyMail(now time.Time, send func(string, studyMailContent) error) error {
	rows, err := a.db.Query(`SELECT av.id,av.criado_em,av.tentativa_em,c.email,coalesce(t.atraso_min,c.atraso_min),av.evento,av.texto,f.nome,CAST(av.filho AS TEXT) FROM estudo_avisos av JOIN filhos f ON f.id=av.filho JOIN estudo_config_aviso c ON c.usuario=av.usuario JOIN agenda i ON i.id=av.agenda LEFT JOIN estudo_config_tipo t ON t.usuario=av.usuario AND t.tipo=i.tipo WHERE av.ativo=1 AND av.lido_em='' AND av.enviado_em='' AND c.email<>'' AND i.estado IN ('Pendente','Em andamento') AND (av.usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=av.usuario AND x.filho=av.filho AND u.ativo=1 AND u.perfil='Responsável'))`)
	if err != nil {
		return err
	}
	type pending struct {
		id                                                   int
		created, attempt, email, event, text, child, childID string
		delay                                                int
	}
	var list []pending
	for rows.Next() {
		var p pending
		if err = rows.Scan(&p.id, &p.created, &p.attempt, &p.email, &p.delay, &p.event, &p.text, &p.child, &p.childID); err != nil {
			rows.Close()
			return err
		}
		list = append(list, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range list {
		created, e := time.Parse(time.RFC3339, p.created)
		if e != nil || now.Before(created.Add(time.Duration(p.delay)*time.Minute)) {
			continue
		}
		if p.attempt != "" {
			attempt, e := time.Parse(time.RFC3339, p.attempt)
			if e == nil && now.Before(attempt.Add(15*time.Minute)) {
				continue
			}
		}
		err = func() error {
			a.alertsMu.Lock()
			defer a.alertsMu.Unlock()
			stamp := now.UTC().Format(time.RFC3339)
			result, e := a.db.Exec(`UPDATE estudo_avisos SET tentativa_em=? WHERE id=? AND ativo=1 AND lido_em='' AND enviado_em='' AND EXISTS(SELECT 1 FROM agenda i WHERE i.id=estudo_avisos.agenda AND i.estado IN ('Pendente','Em andamento')) AND (usuario=0 OR EXISTS(SELECT 1 FROM acessos x JOIN usuarios u ON u.id=x.usuario WHERE x.usuario=estudo_avisos.usuario AND x.filho=estudo_avisos.filho AND u.ativo=1 AND u.perfil='Responsável')) AND EXISTS(SELECT 1 FROM estudo_config_aviso c JOIN agenda i ON i.id=estudo_avisos.agenda LEFT JOIN estudo_config_tipo t ON t.usuario=c.usuario AND t.tipo=i.tipo WHERE c.usuario=estudo_avisos.usuario AND c.email=? AND coalesce(t.atraso_min,c.atraso_min)=?) AND texto=? AND EXISTS(SELECT 1 FROM filhos f WHERE f.id=estudo_avisos.filho AND f.nome=?)`, stamp, p.id, p.email, p.delay, p.text, p.child)
			if e != nil {
				return e
			}
			n, e := result.RowsAffected()
			if e != nil {
				return e
			}
			if n == 0 {
				return nil
			}
			var subjectID, taskID int
			var subjectName string
			e = a.db.QueryRow(`SELECT i.id,coalesce(i.materia,0),coalesce(m.nome,'') FROM estudo_avisos av JOIN agenda i ON i.id=av.agenda LEFT JOIN materias m ON m.id=i.materia AND m.matricula=i.matricula WHERE av.id=?`, p.id).Scan(&taskID, &subjectID, &subjectName)
			if e != nil {
				return e
			}
			content := studyMailContent{Child: p.child, Text: p.text, Subject: subjectName, Link: taskEmailURL(os.Getenv("GESTOR_URL_PUBLICA"), taskID), Overdue: strings.HasPrefix(p.event, "atraso:")}
			if subjectID != 0 {
				studyNow, _, clockErr := referenceNowDB(a.db, p.childID, now)
				if clockErr != nil {
					return clockErr
				}
				content.NextLesson, e = a.nextLessonForMail(subjectID, studyNow)
				if e != nil {
					return e
				}
			}
			if e = send(p.email, content); e != nil {
				log.Print("Falha ao enviar aviso de estudos; haverá nova tentativa.")
				return nil
			}
			_, e = a.db.Exec(`UPDATE estudo_avisos SET enviado_em=? WHERE id=?`, stamp, p.id)
			return e
		}()
		if err != nil {
			return err
		}
	}
	return nil
}

// A origem pública é configurada pelo administrador, nunca pelo cabeçalho HTTP.
func taskEmailURL(base string, id int) string {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || id < 1 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return ""
	}
	u.Path = "/tarefa"
	u.RawQuery = url.Values{"id": {strconv.Itoa(id)}}.Encode()
	return u.String()
}
func (a *app) startStudyAlertWorker() {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			now := time.Now()
			if err := a.createStudyAlerts(now); err != nil {
				log.Print("Falha ao preparar avisos de estudos.")
			} else {
				if c := readSMTPConfig(); c.configured() {
					if err := a.pendingStudyMail(now, func(to string, content studyMailContent) error { return sendStudyMail(c, to, content) }); err != nil {
						log.Print("Falha ao processar avisos de estudos.")
					}
				}
				if c := readPushConfig(); c.configured() {
					if err := a.sendPendingPush(now, func(s webpush.Subscription, message pushMessage) (int, error) { return deliverPush(c, s, message) }); err != nil {
						log.Print("Falha ao processar notificações push.")
					}
				}
			}
			<-ticker.C
		}
	}()
}
func (a *app) studyAlerts(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID != 0 && u.Role != "Responsável" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		id, e := strconv.Atoi(r.PostForm.Get("id"))
		if e != nil || id < 1 {
			http.Error(w, "Aviso inválido", 400)
			return
		}
		if err := a.markStudyAlertRead(u, id); err != nil {
			respondServiceError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	alerts, err := a.listStudyAlerts(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(alerts)
}
