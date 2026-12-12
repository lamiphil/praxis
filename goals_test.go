package main

import (
	"testing"
)

func addHabit(t *testing.T, store *Store, h Habit) int64 {
	t.Helper()
	if h.ActiveFrom == "" {
		h.ActiveFrom = "2026-11-02"
	}
	if err := store.SaveHabit(h); err != nil {
		t.Fatalf("save %s: %v", h.Name, err)
	}
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	for _, existing := range habits {
		if existing.Name == h.Name {
			return existing.ID
		}
	}
	t.Fatalf("habit %s not found", h.Name)
	return 0
}

// saveTicks saves each date with the listed habits done.
func saveTicks(t *testing.T, store *Store, ticks map[string][]int64) {
	t.Helper()
	for date, ids := range ticks {
		done := map[int64]bool{}
		for _, id := range ids {
			done[id] = true
		}
		if err := store.SaveDay(date, "2026-12-31", nil, done); err != nil {
			t.Fatalf("save %s: %v", date, err)
		}
	}
}

// goalScenario: Lecture daily, Gym 3×/week, Gaming suivi; today is
// Wednesday 2026-11-18 (week of the 16th).
func goalScenario(t *testing.T) (*Store, int64, int64, int64) {
	store := testStore(t)
	lecture := addHabit(t, store, Habit{Name: "Lecture", Position: 3})
	gym := addHabit(t, store, Habit{Name: "Gym", Position: 4, Period: PeriodWeek, Target: 3})
	gaming := addHabit(t, store, Habit{Name: "Gaming", Position: 5, Suivi: true})
	saveTicks(t, store, map[string][]int64{
		"2026-11-02": {gym},
		"2026-11-04": {gym, gaming},
		"2026-11-06": {gym},
		"2026-11-09": {gym},
		"2026-11-11": {gym},
		"2026-11-13": {gym},
		"2026-11-14": {lecture},
		"2026-11-15": {lecture},
		"2026-11-16": {lecture, gym, gaming},
		"2026-11-17": {lecture},
		"2026-11-18": {}, // saved, nothing done yet today
	})
	return store, lecture, gym, gaming
}

func TestGoalReportExcludesSuivisAndJudgesPerPeriod(t *testing.T) {
	store, lecture, gym, gaming := goalScenario(t)
	goals, follows, err := store.GoalReport("2026-10-20", "2026-11-18")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]GoalStat{}
	for _, g := range goals {
		byID[g.ID] = g
	}
	if _, ok := byID[gaming]; ok {
		t.Fatal("a suivi must not be reported as a goal")
	}
	// Daily: today is saved but not done yet, so it neither breaks the
	// streak nor lowers the rate. 10 judged days (11 saved minus today).
	if g := byID[lecture]; g.Streak != 4 || g.Judged != 10 || g.Reached != 4 || g.Rate != 40 || g.Current != 0 {
		t.Fatalf("unexpected daily goal: %+v", g)
	}
	// Weekly: two full weeks reached, the ongoing week (1/3) is not judged.
	if g := byID[gym]; g.Streak != 2 || g.Judged != 2 || g.Reached != 2 || g.Rate != 100 || g.Current != 1 || g.Period != PeriodWeek {
		t.Fatalf("unexpected weekly goal: %+v", g)
	}
	if len(follows) != 1 || follows[0].ID != gaming || follows[0].Done != 2 || follows[0].Saved != 11 {
		t.Fatalf("unexpected suivis: %+v", follows)
	}
}

func TestWeeklyStreakBreaksOnMissedWeek(t *testing.T) {
	store, _, gym, _ := goalScenario(t)
	// Week of the 9th drops to 2/3: the streak ends there.
	saveTicks(t, store, map[string][]int64{"2026-11-13": {}})
	goals, _, err := store.GoalReport("2026-10-20", "2026-11-18")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range goals {
		if g.ID == gym && (g.Streak != 0 || g.Reached != 1 || g.Judged != 2) {
			t.Fatalf("unexpected weekly goal after a missed week: %+v", g)
		}
	}
	// Reaching the ongoing week counts at once.
	saveTicks(t, store, map[string][]int64{"2026-11-17": {gym}, "2026-11-18": {gym}})
	goals, _, err = store.GoalReport("2026-10-20", "2026-11-18")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range goals {
		if g.ID == gym && (g.Streak != 1 || g.Current != 3 || g.Judged != 3) {
			t.Fatalf("reached ongoing week not counted: %+v", g)
		}
	}
}

func TestDayStatusCountsOnlyDailyGoals(t *testing.T) {
	store, _, _, _ := goalScenario(t)
	statuses, err := store.DayStatuses("2026-11-16", "2026-11-16")
	if err != nil {
		t.Fatal(err)
	}
	// Lire, Bouger (seed, from the 15th) and Lecture are daily goals; Gym is
	// weekly and Gaming a suivi, both done that day but not counted.
	if s := statuses["2026-11-16"]; s.Goals != 3 || s.GoalsDone != 1 {
		t.Fatalf("unexpected day status: %+v", s)
	}
}

func TestDayReportsPeriodProgress(t *testing.T) {
	store, _, gym, gaming := goalScenario(t)
	day, err := store.Day("2026-11-16")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range day.Habits {
		switch h.ID {
		case gym:
			// The 16th itself is excluded: Journée adds its own checkbox.
			if h.PeriodDone != 0 || !h.Done || h.Target != 3 {
				t.Fatalf("unexpected gym on the 16th: %+v", h)
			}
		case gaming:
			if !h.Suivi || h.PeriodDone != 0 {
				t.Fatalf("unexpected suivi: %+v", h)
			}
		}
	}
	day, err = store.Day("2026-11-18")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range day.Habits {
		if h.ID == gym && h.PeriodDone != 1 {
			t.Fatalf("gym progress on the 18th = %d, want 1", h.PeriodDone)
		}
	}
}

func TestHabitFrequencyValidation(t *testing.T) {
	store := testStore(t)
	if err := store.SaveHabit(Habit{Name: "Trop", Position: 3, ActiveFrom: "2026-11-02", Period: PeriodWeek, Target: 8}); err == nil {
		t.Fatal("8 times a week was accepted")
	}
	if err := store.SaveHabit(Habit{Name: "Bizarre", Position: 3, ActiveFrom: "2026-11-02", Period: "year"}); err == nil {
		t.Fatal("an unknown period was accepted")
	}
	unknown := int64(99)
	if err := store.SaveHabit(Habit{Name: "Perdue", Position: 3, ActiveFrom: "2026-11-02", CategoryID: &unknown}); err == nil {
		t.Fatal("an unknown category was accepted")
	}
	// A suivi has no frequency: whatever is posted, it is stored daily.
	id := addHabit(t, store, Habit{Name: "Plaisir", Position: 3, Suivi: true, Period: PeriodWeek, Target: 4})
	habits, _ := store.Habits()
	for _, h := range habits {
		if h.ID == id && (h.Period != PeriodDay || h.Target != 1 || !h.Suivi) {
			t.Fatalf("suivi not normalized: %+v", h)
		}
	}
}

func TestCategoriesAssignAndDelete(t *testing.T) {
	store := testStore(t)
	social, err := store.SaveCategory(Category{Name: "Social", Emoji: "🫂", Color: "violet"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveCategory(Category{Name: "X", Color: "plaid"}); err == nil {
		t.Fatal("an unknown color was accepted")
	}
	amis := addHabit(t, store, Habit{Name: "Amis", Position: 3, CategoryID: &social})
	if err := store.SaveMeasurement(Measurement{Name: "Appels", Kind: KindNumeric, Step: 1, Min: 0, Max: 10, CategoryID: &social}); err != nil {
		t.Fatal(err)
	}
	saveTicks(t, store, map[string][]int64{"2026-11-15": {amis}})
	categories, err := store.Categories()
	if err != nil {
		t.Fatal(err)
	}
	if len(categories) != 1 || categories[0].HabitCount != 1 || categories[0].MeasurementCount != 1 || categories[0].Emoji != "🫂" {
		t.Fatalf("unexpected categories: %+v", categories)
	}
	if err := store.DeleteCategory(social); err != nil {
		t.Fatal(err)
	}
	habits, _ := store.Habits()
	for _, h := range habits {
		if h.ID == amis && (h.CategoryID != nil || h.ValueCount != 1) {
			t.Fatalf("deleting the category must keep the habit and its data: %+v", h)
		}
	}
	m := measurementByKey(t, store, "appels")
	if m.CategoryID != nil {
		t.Fatalf("measurement still in a deleted category: %+v", m)
	}
}

func TestHiddenIsVisualOnly(t *testing.T) {
	store := testStore(t)
	id := addHabit(t, store, Habit{Name: "Discret", Position: 3, Hidden: true})
	if err := store.SaveMeasurement(Measurement{Name: "Secret", Kind: KindNumeric, Step: 1, Min: 0, Max: 10, Hidden: true}); err != nil {
		t.Fatal(err)
	}
	if m := measurementByKey(t, store, "secret"); !m.Hidden {
		t.Fatalf("measurement lost its hidden flag: %+v", m)
	}
	saveTicks(t, store, map[string][]int64{"2026-11-16": {id}})
	day, err := store.Day("2026-11-16")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range day.Habits {
		if h.ID == id {
			found = h.Hidden && h.Done
		}
	}
	if !found {
		t.Fatal("hidden habit missing from the day or not done")
	}
	statuses, err := store.DayStatuses("2026-11-16", "2026-11-16")
	if err != nil {
		t.Fatal(err)
	}
	// Lire, Bouger and Discret are daily goals; the hidden one still counts.
	if s := statuses["2026-11-16"]; s.Goals != 3 || s.GoalsDone != 1 {
		t.Fatalf("hidden goal must still count: %+v", s)
	}
}
