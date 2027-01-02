package main

import (
	"embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sort"
	"time"
)

//go:embed planejamento.html
var planningFiles embed.FS
var planningTemplate = template.Must(template.ParseFS(planningFiles, "planejamento.html"))

const planningSchema = `
CREATE TABLE IF NOT EXISTS estudo_rotina(filho INTEGER NOT NULL REFERENCES filhos(id) ON DELETE CASCADE, dia INTEGER NOT NULL CHECK(dia BETWEEN 0 AND 6), minutos INTEGER NOT NULL CHECK(minutos BETWEEN 0 AND 1440), outras INTEGER NOT NULL CHECK(outras BETWEEN 0 AND minutos), PRIMARY KEY(filho,dia));
CREATE TABLE IF NOT EXISTS estudo_excecao(filho INTEGER NOT NULL REFERENCES filhos(id) ON DELETE CASCADE, data TEXT NOT NULL, minutos INTEGER NOT NULL CHECK(minutos BETWEEN 0 AND 1440), outras INTEGER NOT NULL CHECK(outras BETWEEN 0 AND minutos), PRIMARY KEY(filho,data));
CREATE TABLE IF NOT EXISTS estudo_tarefas(agenda INTEGER PRIMARY KEY REFERENCES agenda(id) ON DELETE CASCADE, minutos INTEGER NOT NULL CHECK(minutos BETWEEN 1 AND 10080), antecedencia INTEGER NOT NULL CHECK(antecedencia BETWEEN 0 AND 365), prazo_manual TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS estudo_progresso(agenda INTEGER NOT NULL REFERENCES agenda(id) ON DELETE CASCADE, data TEXT NOT NULL, minutos INTEGER NOT NULL CHECK(minutos BETWEEN 0 AND 1440), PRIMARY KEY(agenda,data));
CREATE TABLE IF NOT EXISTS estudo_aulas_extra(materia INTEGER NOT NULL REFERENCES materias(id) ON DELETE CASCADE, data TEXT NOT NULL, PRIMARY KEY(materia,data));`

type planTask struct {
	ID, Title, Kind, Subject, SchoolDay, Deadline, DeadlineTime, Manual, Warning string
	Minutes, Advance, Done, Remaining                                            int
	Scheduled, Overdue                                                           bool
}
type planSlot struct {
	Date, Label                 string
	Capacity, Other, Used, Done int
	Entries                     []planEntry
	Extra                       bool
}
type planEntry struct {
	ID, Title string
	Minutes   int
	Deadline  string
}
type planWeek struct {
	Index          int
	Name           string
	Minutes, Other int
}
type typeDelay struct {
	Type    string
	Minutes int
	Custom  bool
}

var plannedTaskTypes = []string{"Estudo ou revisão", "Lição de casa", "Entrega de trabalho", "Prova ou avaliação", "Apresentação"}

type planningPage struct {
	Children, Subjects, Exceptions, ExtraLessons, Completed []row
	Child, ChildName, Today, Error                          string
	Email                                                   string
	Delay                                                   int
	SMTPReady, MailFailure                                  bool
	Tasks                                                   []planTask
	Week                                                    []planWeek
	Slots                                                   []planSlot
	Reminders, Overdue                                      []planTask
	TypeDelays                                              []typeDelay
	ReferenceActive                                         bool
}

type studyDay struct{ Total, Other, Done int }

func nextLessonDate(start time.Time, weekdays []time.Weekday, extra []time.Time) (time.Time, bool) {
	var next time.Time
	for _, day := range weekdays {
		delta := (int(day) - int(start.Weekday()) + 7) % 7
		if delta == 0 {
			delta = 7
		}
		candidate := start.AddDate(0, 0, delta)
		if next.IsZero() || candidate.Before(next) {
			next = candidate
		}
	}
	for _, candidate := range extra {
		if candidate.After(start) && (next.IsZero() || candidate.Before(next)) {
			next = candidate
		}
	}
	return next, !next.IsZero()
}

// Without an explicit time the deadline remains valid through the entire calendar day.
func studyTaskOverdue(date, hour string, now time.Time) bool {
	day, err := time.ParseInLocation(time.DateOnly, date, now.Location())
	if err != nil {
		return false
	}
	if hour != "" {
		due, e := time.ParseInLocation("2006-01-02 15:04", date+" "+hour, now.Location())
		if e == nil {
			return !now.Before(due)
		}
	}
	return !now.Before(day.AddDate(0, 0, 1))
}

// The plan is recomputed from current pending tasks; an allocation never consumes the delivery date.
func allocateStudy(today time.Time, tasks []planTask, capacity func(time.Time) studyDay) ([]planTask, []planSlot) {
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Deadline == "" {
			return false
		}
		if tasks[j].Deadline == "" {
			return true
		}
		return tasks[i].Deadline < tasks[j].Deadline
	})
	slots := map[string]*planSlot{}
	for i := range tasks {
		t := &tasks[i]
		t.Remaining = max(0, t.Minutes-t.Done)
		if t.Minutes == 0 || t.Deadline == "" {
			continue
		}
		due, e := time.ParseInLocation(time.DateOnly, t.Deadline, today.Location())
		if e != nil {
			continue
		}
		start := today
		if day, e := time.ParseInLocation(time.DateOnly, t.SchoolDay, today.Location()); e == nil && day.After(start) {
			start = day
		}
		for date := start; date.Before(due) && date.Before(today.AddDate(1, 0, 0)) && t.Remaining > 0; date = date.AddDate(0, 0, 1) {
			key := date.Format(time.DateOnly)
			slot := slots[key]
			if slot == nil {
				c := capacity(date)
				slot = &planSlot{Date: key, Label: date.Format("02/01/2006"), Capacity: c.Total, Other: c.Other, Done: c.Done}
				slots[key] = slot
			}
			available := slot.Capacity - slot.Other - slot.Used - slot.Done
			if available <= 0 {
				continue
			}
			amount := min(available, t.Remaining)
			slot.Used += amount
			t.Remaining -= amount
			slot.Entries = append(slot.Entries, planEntry{ID: t.ID, Title: t.Title, Minutes: amount, Deadline: t.Deadline})
			t.Scheduled = true
		}
		if t.Remaining > 0 {
			t.Warning = fmt.Sprintf("Faltam %d min sem espaço antes da entrega. Ajuste a rotina ou acrescente um dia extra.", t.Remaining)
		}
	}
	var result []planSlot
	for _, s := range slots {
		if len(s.Entries) > 0 {
			result = append(result, *s)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Date < result[j].Date })
	return tasks, result
}

func (a *app) planning(w http.ResponseWriter, r *http.Request, u identity) {
	if u.ID != 0 && u.Role != "Responsável" {
		http.NotFound(w, r)
		return
	}
	var children []row
	var err error
	children, err = a.listAccessibleChildren(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	child := r.URL.Query().Get("filho")
	if child == "" && len(children) > 0 {
		child = children[0].ID
	}
	name := ""
	for _, c := range children {
		if c.ID == child {
			name = c.Cells[0]
		}
	}
	if child != "" && name == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		if child == "" {
			http.NotFound(w, r)
			return
		}
		if err = a.applyPlanning(u, child, commandFromForm(r.PostForm)); err != nil {
			respondServiceError(w, r, err)
			return
		}
		if e := a.createStudyAlerts(time.Now()); e != nil {
			log.Print("Falha ao preparar avisos de estudos.")
		}
		http.Redirect(w, r, "/planejamento?filho="+child, 303)
		return
	}
	now, active, err := a.referenceNow(child)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v := planningPage{Children: children, Child: child, ChildName: name, Today: now.Format(time.DateOnly), ReferenceActive: active}
	settings, err := a.queryStudyAlertSettings(u)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}
	v.Email, v.Delay, v.SMTPReady, v.MailFailure, v.TypeDelays = settings.Email, settings.Delay, settings.SMTPReady, settings.MailFailure, settings.TypeDelays
	if child != "" {
		plan, e := a.queryStudyPlan(u, child, now)
		if e != nil {
			respondServiceError(w, r, e)
			return
		}
		v.Subjects, v.Exceptions, v.ExtraLessons, v.Completed = plan.Subjects, plan.Exceptions, plan.ExtraLessons, plan.Completed
		v.Tasks, v.Reminders, v.Overdue, v.Week, v.Slots = plan.Tasks, plan.Reminders, plan.Overdue, plan.Week, plan.Slots
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err = planningTemplate.Execute(w, v); err != nil {
		return
	}
}
