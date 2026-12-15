package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type objectivesPage struct {
	ObjectiveReport
	Habits       []objectiveSource `json:"habits"`
	Measurements []objectiveSource `json:"measurements"`
	New          Objective         `json:"new"`
}

func (a *App) apiObjectives(w http.ResponseWriter, r *http.Request) {
	window := 90
	switch r.URL.Query().Get("jours") {
	case "30":
		window = 30
	case "365":
		window = 365
	}
	today := a.today()
	report, err := a.store.ObjectiveReport(today, window)
	if err != nil {
		a.serverError(w, err)
		return
	}
	habits, measurements, err := a.store.ObjectiveSources(today)
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, objectivesPage{
		ObjectiveReport: report, Habits: habits, Measurements: measurements,
		New: Objective{Evaluator: EvalCount, Cadence: PeriodWeek, Comparator: ">=", Importance: "normal", StartDate: today},
	})
}

func formID(r *http.Request, field string) (*int64, error) {
	raw := strings.TrimSpace(r.FormValue(field))
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("identifiant invalide: " + field)
	}
	return &id, nil
}

func requiredID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("id manquant")
	}
	return id, nil
}

func (a *App) saveObjectiveAction(r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		return errors.New("requête invalide")
	}
	id, err := optionalInt64(r.FormValue("id"))
	if err != nil {
		return errors.New("identifiant invalide")
	}
	o := Objective{
		ID: id, Name: r.FormValue("name"), Evaluator: r.FormValue("evaluator"), Cadence: r.FormValue("cadence"),
		Comparator: r.FormValue("comparator"), StartDate: strings.TrimSpace(r.FormValue("start_date")),
		Deadline: strings.TrimSpace(r.FormValue("deadline")), Importance: r.FormValue("importance"),
	}
	if o.HabitID, err = formID(r, "habit_id"); err != nil {
		return err
	}
	if o.MeasurementID, err = formID(r, "measurement_id"); err != nil {
		return err
	}
	if o.CategoryID, err = parseCategoryID(r); err != nil {
		return err
	}
	if o.Target, err = parseDecimal(r.FormValue("target")); err != nil {
		return errors.New("cible invalide")
	}
	if o.Baseline, err = parseDecimal(r.FormValue("baseline")); err != nil {
		return errors.New("point de départ invalide")
	}
	_, err = a.store.SaveObjective(o)
	return err
}

func (a *App) archiveObjectiveAction(r *http.Request) error {
	id, err := requiredID(r)
	if err != nil {
		return err
	}
	return a.store.ArchiveObjective(id, r.FormValue("archived") == "1")
}

func (a *App) deleteObjectiveAction(r *http.Request) error {
	id, err := requiredID(r)
	if err != nil {
		return err
	}
	return a.store.DeleteObjective(id)
}

func (a *App) milestoneAction(r *http.Request) error {
	id, err := requiredID(r)
	if err != nil {
		return err
	}
	date := ""
	if r.FormValue("achieved") == "1" {
		date = a.today()
	}
	return a.store.SetMilestone(id, date)
}

func (a *App) reflectionAction(r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		return errors.New("requête invalide")
	}
	reflection := Reflection{
		Worked: r.FormValue("worked"), Blocked: r.FormValue("blocked"), Note: r.FormValue("note"),
		Choices: map[string]string{},
	}
	for key, values := range r.PostForm {
		if id, ok := strings.CutPrefix(key, "choice_"); ok && len(values) > 0 && values[0] != "" {
			if _, err := strconv.ParseInt(id, 10, 64); err == nil {
				reflection.Choices[id] = values[0]
			}
		}
	}
	return a.store.SaveReflection(r.FormValue("cadence"), r.FormValue("start"), reflection)
}
