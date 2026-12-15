package main

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
)

func fp(v float64) *float64 { return &v }

func findView(t *testing.T, r ObjectiveReport, id int64) ObjectiveView {
	t.Helper()
	for _, v := range r.Objectives {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("objective %d missing", id)
	return ObjectiveView{}
}

// Seeded habits start on 2026-11-15. Lire is done on given dates.
func tickLire(t *testing.T, store *Store, today string, dates ...string) int64 {
	t.Helper()
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	id := habits[0].ID
	for _, date := range dates {
		if err := store.SaveDay(date, today, nil, map[int64]bool{id: true}); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestWeeklyCountObjectiveFreezesClosedWeeks(t *testing.T) {
	store := testStore(t)
	today := "2026-12-02" // Wednesday
	lire := tickLire(t, store, today, "2026-11-16", "2026-11-17", "2026-11-24", "2026-11-30", "2026-12-01")
	id, err := store.SaveObjective(Objective{Name: "Lire 2×/sem.", Evaluator: EvalCount, HabitID: &lire,
		Cadence: PeriodWeek, Target: fp(2), StartDate: "2026-11-16", Importance: "high"})
	if err != nil {
		t.Fatal(err)
	}
	v := findView(t, mustReport(t, store, today), id)
	if len(v.History) != 2 || !v.History[1].Met || v.History[0].Met || !v.History[0].Frozen {
		t.Fatalf("history = %+v", v.History)
	}
	// Two closed weeks (1 met) plus the ongoing week, already met.
	if v.Status != StatusAchieved || v.Hits != 2 || v.Judged != 3 || v.Discipline != 67 || v.Streak != 1 {
		t.Fatalf("view = status %s hits %d judged %d discipline %d streak %d", v.Status, v.Hits, v.Judged, v.Discipline, v.Streak)
	}

	// An edit applies to future periods only: frozen weeks keep the old target.
	o, _ := store.objective(id)
	o.Target, o.Name = fp(1), "Lire 1×/sem."
	if _, err := store.SaveObjective(o); err != nil {
		t.Fatal(err)
	}
	v = findView(t, mustReport(t, store, today), id)
	if v.History[0].Met || *v.History[0].Target != 2 || v.History[0].Name != "Lire 2×/sem." {
		t.Fatalf("frozen period changed: %+v", v.History[0])
	}
	o.Cadence = PeriodMonth
	if _, err := store.SaveObjective(o); err == nil {
		t.Fatal("changing the rhythm of a frozen objective must fail")
	}
}

func TestThresholdTrendAndMilestone(t *testing.T) {
	store := testStore(t)
	today := "2026-11-30"
	sleep, err := store.MeasurementByKey("sommeil")
	if err != nil {
		t.Fatal(err)
	}
	for date, hours := range map[string]float64{"2026-11-20": 6, "2026-11-21": 7, "2026-11-29": 8, "2026-11-30": 8} {
		if err := store.SaveDay(date, today, map[int64]*float64{sleep.ID: fp(hours)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	threshold, err := store.SaveObjective(Objective{Name: "Dormir 7 h", Evaluator: EvalThreshold, MeasurementID: &sleep.ID,
		Cadence: PeriodWeek, Target: fp(7), StartDate: "2026-11-16"})
	if err != nil {
		t.Fatal(err)
	}
	trend, err := store.SaveObjective(Objective{Name: "Monter à 8 h", Evaluator: EvalTrend, MeasurementID: &sleep.ID,
		Baseline: fp(6), Target: fp(8), StartDate: "2026-11-16", Deadline: "2026-12-31"})
	if err != nil {
		t.Fatal(err)
	}
	milestone, err := store.SaveObjective(Objective{Name: "Courir 10 km", Evaluator: EvalMilestone, StartDate: "2026-11-16"})
	if err != nil {
		t.Fatal(err)
	}
	r := mustReport(t, store, today)
	th := findView(t, r, threshold)
	// Week of 16–22: mean 6.5 h misses 7 h; the current week (8 h) meets it.
	if th.History[1].Met || th.History[1].Score != 93 || th.Status != StatusOnTrack {
		t.Fatalf("threshold = %+v / %s", th.History, th.Status)
	}
	tr := findView(t, r, trend)
	// Recent mean (6+7+8+8)/4 = 7.25 → 62 % of the way from 6 to 8.
	if tr.Progress != 63 || tr.Status == StatusAchieved {
		t.Fatalf("trend progress = %d status %s", tr.Progress, tr.Status)
	}
	if ms := findView(t, r, milestone); ms.Status != StatusPending || ms.Progress != -1 {
		t.Fatalf("milestone = %+v", ms)
	}
	if err := store.SetMilestone(milestone, today); err != nil {
		t.Fatal(err)
	}
	if ms := findView(t, mustReport(t, store, today), milestone); ms.Status != StatusAchieved || ms.Progress != 100 {
		t.Fatalf("milestone after tick = %+v", ms)
	}
}

func TestScoresAreImportanceWeighted(t *testing.T) {
	store := testStore(t)
	today := "2026-12-02"
	lire := tickLire(t, store, today, "2026-11-16", "2026-11-17")
	if _, err := store.SaveObjective(Objective{Name: "Haut", Evaluator: EvalCount, HabitID: &lire, Cadence: PeriodWeek,
		Target: fp(2), StartDate: "2026-11-16", Importance: "high"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveObjective(Objective{Name: "Bas", Evaluator: EvalCount, HabitID: &lire, Cadence: PeriodMonth,
		Target: fp(5), StartDate: "2026-11-01", Importance: "low"}); err != nil {
		t.Fatal(err)
	}
	r := mustReport(t, store, today)
	// Haut: 1 of 2 closed weeks → 50 %, weight 2. Bas: November missed → 0 %, weight 0.5.
	if r.Discipline != 40 {
		t.Fatalf("discipline = %d, want 40", r.Discipline)
	}
	var week *Recap
	for i := range r.Recaps {
		if r.Recaps[i].Cadence == PeriodWeek {
			week = &r.Recaps[i]
		}
	}
	if week == nil || week.Start != "2026-11-23" || week.Total != 1 || week.Met != 0 || len(week.Watch) != 1 {
		t.Fatalf("weekly recap = %+v", week)
	}
	if err := store.SaveReflection(PeriodWeek, "2026-11-23", Reflection{Worked: "Le matin", Choices: map[string]string{"1": "adjust", "2": "bad"}}); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Reflection(PeriodWeek, "2026-11-23")
	if err != nil || !saved.Saved || saved.Worked != "Le matin" || saved.Choices["1"] != "adjust" || len(saved.Choices) != 1 {
		t.Fatalf("reflection = %+v %v", saved, err)
	}
}

func TestObjectiveSourcesCannotBeDeleted(t *testing.T) {
	store := testStore(t)
	habits, _ := store.Habits()
	id := habits[1].ID
	if _, err := store.SaveObjective(Objective{Name: "Bouger", Evaluator: EvalCount, HabitID: &id, Cadence: PeriodDay, StartDate: "2026-11-15"}); err != nil {
		t.Fatal(err)
	}
	if err := store.ArchiveHabit(id, "2026-11-15"); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteHabit(id); err == nil {
		t.Fatal("deleting a habit an objective counts must fail")
	}
}

func TestObjectiveValidation(t *testing.T) {
	store := testStore(t)
	habits, _ := store.Habits()
	id := habits[0].ID
	for name, o := range map[string]Objective{
		"no name":         {Evaluator: EvalCount, HabitID: &id, Cadence: PeriodWeek, Target: fp(1), StartDate: "2026-11-15"},
		"no habit":        {Name: "x", Evaluator: EvalCount, Cadence: PeriodWeek, Target: fp(1), StartDate: "2026-11-15"},
		"too many":        {Name: "x", Evaluator: EvalCount, HabitID: &id, Cadence: PeriodWeek, Target: fp(8), StartDate: "2026-11-15"},
		"no deadline":     {Name: "x", Evaluator: EvalCount, HabitID: &id, Cadence: CadenceDeadline, Target: fp(8), StartDate: "2026-11-15"},
		"flat trend":      {Name: "x", Evaluator: EvalTrend, MeasurementID: &id, Baseline: fp(1), Target: fp(1), StartDate: "2026-11-15", Deadline: "2026-12-01"},
		"bad importance":  {Name: "x", Evaluator: EvalMilestone, StartDate: "2026-11-15", Importance: "huge"},
		"deadline before": {Name: "x", Evaluator: EvalMilestone, StartDate: "2026-11-15", Deadline: "2026-11-01"},
	} {
		if _, err := store.SaveObjective(o); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestAPIObjectives(t *testing.T) {
	_, mux := testApp(t)
	page := decodeJSON[objectivesPage](t, serve(t, mux, http.MethodGet, "/api/objectives", nil))
	if len(page.Habits) != 2 || page.Window != 90 || page.New.StartDate != "2026-11-15" || page.Progress != -1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	form := url.Values{"name": {"Lire"}, "evaluator": {"count"}, "habit_id": {strconv.FormatInt(page.Habits[0].ID, 10)},
		"cadence": {"week"}, "target": {"3"}, "start_date": {"2026-11-15"}, "importance": {"high"}}
	if r := serve(t, mux, http.MethodPost, "/api/objectives", form); r.Code != http.StatusNoContent {
		t.Fatalf("create = %d: %s", r.Code, r.Body.String())
	}
	if r := serve(t, mux, http.MethodPost, "/api/objectives", url.Values{"name": {"x"}, "evaluator": {"count"}}); r.Code != http.StatusBadRequest {
		t.Fatalf("invalid create = %d", r.Code)
	}
	page = decodeJSON[objectivesPage](t, serve(t, mux, http.MethodGet, "/api/objectives?jours=30", nil))
	if len(page.Objectives) != 1 || page.Objectives[0].Importance != "high" || page.Window != 30 {
		t.Fatalf("objectives = %+v", page.Objectives)
	}
	id := strconv.FormatInt(page.Objectives[0].ID, 10)
	for _, step := range []struct {
		path string
		form url.Values
	}{
		{"/api/objectives/archive", url.Values{"id": {id}, "archived": {"1"}}},
		{"/api/objectives/reflection", url.Values{"cadence": {"week"}, "start": {"2026-11-09"}, "worked": {"ok"}, "choice_" + id: {"keep"}}},
		{"/api/objectives/delete", url.Values{"id": {id}}},
	} {
		if r := serve(t, mux, http.MethodPost, step.path, step.form); r.Code != http.StatusNoContent {
			t.Fatalf("POST %s = %d: %s", step.path, r.Code, r.Body.String())
		}
	}
	if r := serve(t, mux, http.MethodGet, "/objectives", nil); r.Code != http.StatusOK && r.Code != http.StatusNotFound {
		t.Fatalf("GET /objectives = %d", r.Code)
	}
}

func mustReport(t *testing.T, store *Store, today string) ObjectiveReport {
	t.Helper()
	r, err := store.ObjectiveReport(today, 90)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
