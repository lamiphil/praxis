package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	seed := `[
  {"name":"Lire","criterion":"Dix pages"},
  {"name":"Bouger","criterion":"Trente minutes"}
]`
	seedPath := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(seedPath, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(dir, "praxis.db"), seedPath, "2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestSeedAndSaveDay(t *testing.T) {
	store := testStore(t)
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if day.Saved || len(day.Habits) != 2 {
		t.Fatalf("unexpected initial day: saved=%v habits=%d", day.Saved, len(day.Habits))
	}

	done := map[int64]bool{day.Habits[0].ID: true}
	if err := store.SaveDay("2026-11-15", "2026-11-15", nil, done); err != nil {
		t.Fatal(err)
	}

	saved, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Saved {
		t.Fatalf("day should be saved: %+v", saved)
	}
	if !saved.Habits[0].Done || saved.Habits[1].Done {
		t.Fatalf("checkbox values not preserved: %+v", saved.Habits)
	}
}

func TestSaveDayRejectsInvalidInput(t *testing.T) {
	store := testStore(t)
	if err := store.SaveDay("2026-11-16", "2026-11-15", nil, nil); err == nil {
		t.Fatal("expected future day to fail")
	}
	if err := store.SaveDay("not-a-date", "2026-11-15", nil, nil); err == nil {
		t.Fatal("expected malformed day to fail")
	}
}

func TestHabitDatesAreValidated(t *testing.T) {
	store := testStore(t)
	err := store.SaveHabit(Habit{
		Name: "Test", Position: 3, ActiveFrom: "2026-11-15", ActiveUntil: "2026-11-14",
	})
	if err == nil {
		t.Fatal("expected active_until before active_from to fail")
	}
}

func TestHabitRangeCannotHideRecordedValues(t *testing.T) {
	store := testStore(t)
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15", nil, map[int64]bool{day.Habits[0].ID: true}); err != nil {
		t.Fatal(err)
	}
	habit := day.Habits[0]
	habit.ActiveFrom = "2026-11-16"
	if err := store.SaveHabit(habit); err == nil {
		t.Fatal("expected range excluding a recorded value to fail")
	}
	reloaded, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Habits[0].Done {
		t.Fatal("recorded value was not preserved")
	}
}

func TestArchiveAndReactivateHabit(t *testing.T) {
	store := testStore(t)
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	id := habits[0].ID
	if err := store.ArchiveHabit(id, "2026-11-30"); err != nil {
		t.Fatalf("archive failed: %v", err)
	}
	reloaded, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded[0].ActiveUntil != "2026-11-30" {
		t.Fatalf("expected active_until to be set, got %q", reloaded[0].ActiveUntil)
	}
	if err := store.ReactivateHabit(id); err != nil {
		t.Fatalf("reactivate failed: %v", err)
	}
	reloaded, err = store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded[0].ActiveUntil != "" {
		t.Fatalf("expected active_until cleared, got %q", reloaded[0].ActiveUntil)
	}
}

func TestArchiveHabitRejectsDateBeforeActiveFrom(t *testing.T) {
	store := testStore(t)
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ArchiveHabit(habits[0].ID, "2020-01-01"); err == nil {
		t.Fatal("expected archive before active_from to fail")
	}
}

func TestArchiveHabitRejectsHidingRecordedValues(t *testing.T) {
	store := testStore(t)
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15", nil, map[int64]bool{day.Habits[0].ID: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.ArchiveHabit(day.Habits[0].ID, "2026-11-14"); err == nil {
		t.Fatal("expected archive hiding a recorded value to fail")
	}
}

func TestArchiveUnknownHabit(t *testing.T) {
	store := testStore(t)
	if err := store.ArchiveHabit(999999, "2026-11-30"); err == nil {
		t.Fatal("expected archive of unknown habit to fail")
	}
	if err := store.ReactivateHabit(999999); err == nil {
		t.Fatal("expected reactivate of unknown habit to fail")
	}
}

func TestDeleteArchivedHabitErasesValues(t *testing.T) {
	store := testStore(t)
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	id := day.Habits[0].ID
	if err := store.SaveDay("2026-11-15", "2026-11-15", nil, map[int64]bool{id: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.ArchiveHabit(id, "2026-11-15"); err != nil {
		t.Fatal(err)
	}
	before, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	var vc int
	for _, h := range before {
		if h.ID == id {
			vc = h.ValueCount
		}
	}
	if vc != 1 {
		t.Fatalf("expected value count 1 before delete, got %d", vc)
	}
	if err := store.DeleteHabit(id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	after, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range after {
		if h.ID == id {
			t.Fatalf("habit %d should be gone", id)
		}
	}
	day, err = store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range day.Habits {
		if h.ID == id && h.Done {
			t.Fatal("habit value survived delete")
		}
	}
}

func TestDeleteActiveHabitRejected(t *testing.T) {
	store := testStore(t)
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteHabit(habits[0].ID); err == nil {
		t.Fatal("expected delete of active habit to fail")
	}
}

func TestDeleteUnknownHabit(t *testing.T) {
	store := testStore(t)
	if err := store.DeleteHabit(999999); err == nil {
		t.Fatal("expected delete of unknown habit to fail")
	}
}

func TestPurgeMeasurementRejectsActive(t *testing.T) {
	store := testStore(t)
	if err := store.SaveMeasurement(Measurement{Name: "Poids", Step: 1, Min: 0, Max: 500}); err != nil {
		t.Fatal(err)
	}
	ms, err := store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	for _, m := range ms {
		if m.Name == "Poids" {
			id = m.ID
		}
	}
	if id == 0 {
		t.Fatal("Poids not found")
	}
	if err := store.PurgeMeasurement(id); err == nil {
		t.Fatal("expected purge of active measurement to fail")
	}
}

func TestPurgeArchivedMeasurementErasesValues(t *testing.T) {
	store := testStore(t)
	if err := store.SaveMeasurement(Measurement{Name: "Poids", Unit: "kg", Step: 1, Min: 0, Max: 500}); err != nil {
		t.Fatal(err)
	}
	ms, err := store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	var m Measurement
	for _, candidate := range ms {
		if candidate.Name == "Poids" {
			m = candidate
		}
	}
	if m.ID == 0 {
		t.Fatal("Poids not found")
	}
	value := 70.0
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{m.ID: &value}, nil); err != nil {
		t.Fatal(err)
	}
	m.Archived = true
	if err := store.SaveMeasurement(m); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if err := store.PurgeMeasurement(m.ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	ms, err = store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range ms {
		if candidate.ID == m.ID {
			t.Fatal("measurement should be gone")
		}
	}
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	for _, dm := range day.Measurements {
		if dm.Measurement.ID == m.ID {
			t.Fatal("measurement value survived purge")
		}
	}
}

func TestPurgeMeasurementRejectsWhenDerived(t *testing.T) {
	store := testStore(t)
	def := 0.0
	count := Measurement{Name: "Verres", Unit: "verre", Step: 1, Min: 0, Max: 24, DefaultValue: &def}
	if err := store.SaveMeasurement(count); err != nil {
		t.Fatal(err)
	}
	ms, err := store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	var m Measurement
	for _, candidate := range ms {
		if candidate.Name == "Verres" {
			m = candidate
		}
	}
	if m.ID == 0 {
		t.Fatal("Verres not found")
	}
	threshold := 0.0
	mid := m.ID
	linked := Habit{
		Name: "Sans alcool", ActiveFrom: "2026-11-01", Position: 10,
		DerivedMeasurementID: &mid, DerivedOp: "<=", DerivedThreshold: &threshold,
	}
	if err := store.SaveHabit(linked); err != nil {
		t.Fatalf("save linked: %v", err)
	}
	m.Archived = true
	if err := store.SaveMeasurement(m); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if err := store.PurgeMeasurement(m.ID); err == nil {
		t.Fatal("expected purge of linked measurement to fail")
	}
	names, err := store.DerivedByNames()
	if err != nil {
		t.Fatal(err)
	}
	if got := names[m.ID]; got != "Sans alcool" {
		t.Fatalf("expected DerivedByNames to name the habit, got %q", got)
	}
}

func TestPurgeUnknownMeasurement(t *testing.T) {
	store := testStore(t)
	if err := store.PurgeMeasurement(999999); err == nil {
		t.Fatal("expected purge of unknown measurement to fail")
	}
}

func TestReorderHabits(t *testing.T) {
	store := testStore(t)
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ReorderHabits([]int64{habits[1].ID, habits[0].ID}); err != nil {
		t.Fatal(err)
	}
	reordered, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if reordered[0].ID != habits[1].ID || reordered[0].Position != 1 || reordered[1].Position != 2 {
		t.Fatalf("unexpected habit order: %+v", reordered)
	}
	if err := store.ReorderHabits([]int64{habits[0].ID, habits[0].ID}); err == nil {
		t.Fatal("expected duplicate order to fail")
	}
}

func TestEditHabitWithZeroPositionKeepsCurrentPosition(t *testing.T) {
	store := testStore(t)
	habits, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	// habits[0] should have Position 1 initially
	if habits[0].Position != 1 {
		t.Fatalf("expected initial position 1, got %d", habits[0].Position)
	}
	// Edit the habit with Position 0 (simulating missing form field)
	habit := habits[0]
	habit.Name = "Modified Name"
	habit.Position = 0 // Indicate "keep current position"
	if err := store.SaveHabit(habit); err != nil {
		t.Fatal(err)
	}
	// Check that position was preserved
	reloaded, err := store.Habits()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded[0].Position != 1 {
		t.Fatalf("expected position to remain 1, got %d", reloaded[0].Position)
	}
	if reloaded[0].Name != "Modified Name" {
		t.Fatalf("expected name to be updated to 'Modified Name', got %q", reloaded[0].Name)
	}
}

func measurementByKey(t *testing.T, store *Store, key string) Measurement {
	t.Helper()
	measurements, err := store.Measurements()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range measurements {
		if m.Key == key {
			return m
		}
	}
	t.Fatalf("measurement %q not found in %+v", key, measurements)
	return Measurement{}
}

func floatPointer(value float64) *float64 { return &value }
func int64Pointer(value int64) *int64     { return &value }

// linkable sets up a numeric measurement with a default_value so
// validateHabitDerivation accepts a link to it.
func linkable(t *testing.T, store *Store, name, unit string, defaultValue float64) Measurement {
	t.Helper()
	if err := store.SaveMeasurement(Measurement{
		Name: name, Unit: unit, Step: 1, Min: 0, Max: 100,
		DefaultValue: floatPointer(defaultValue),
	}); err != nil {
		t.Fatalf("save measurement: %v", err)
	}
	for _, m := range mustMeasurements(t, store) {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("measurement %s not found", name)
	return Measurement{}
}

func mustMeasurements(t *testing.T, store *Store) []Measurement {
	t.Helper()
	ms, err := store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func TestMeasurementDefaultValueRoundTrip(t *testing.T) {
	store := testStore(t)
	m := linkable(t, store, "Alcool", "verre(s)", 0)
	if m.DefaultValue == nil || *m.DefaultValue != 0 {
		t.Fatalf("default not persisted: %+v", m.DefaultValue)
	}
	// A default outside the bounds is rejected.
	bad := m
	bad.DefaultValue = floatPointer(1000) // above max 100
	if err := store.SaveMeasurement(bad); err == nil {
		t.Fatal("expected out-of-bounds default to fail")
	}
}

func TestSaveDayStoresDefaultWhenBlank(t *testing.T) {
	store := testStore(t)
	m := linkable(t, store, "Alcool", "verre(s)", 0)
	// Posted value is nil (blank) → default (0) stored.
	values := map[int64]*float64{m.ID: nil}
	if err := store.SaveDay("2026-11-15", "2026-11-15", values, nil); err != nil {
		t.Fatal(err)
	}
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, dm := range day.Measurements {
		if dm.ID == m.ID {
			found = true
			if dm.Value == nil || *dm.Value != 0 {
				t.Fatalf("expected default 0 stored, got %+v", dm.Value)
			}
		}
	}
	if !found {
		t.Fatal("measurement not loaded")
	}
}

func TestSaveDayWithoutDefaultStillClearsBlank(t *testing.T) {
	store := testStore(t)
	// A measurement WITHOUT default keeps historical behavior: blank deletes.
	if err := store.SaveMeasurement(Measurement{Name: "Poids", Step: 1, Min: 0, Max: 500}); err != nil {
		t.Fatal(err)
	}
	ms := mustMeasurements(t, store)
	var poids Measurement
	for _, m := range ms {
		if m.Name == "Poids" {
			poids = m
		}
	}
	// First save a value, then clear it.
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{poids.ID: floatPointer(80)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{poids.ID: nil}, nil); err != nil {
		t.Fatal(err)
	}
	day, _ := store.Day("2026-11-15")
	for _, dm := range day.Measurements {
		if dm.ID == poids.ID && dm.Value != nil {
			t.Fatalf("expected blank to clear, got %+v", dm.Value)
		}
	}
}

func TestHabitDerivationValidation(t *testing.T) {
	store := testStore(t)
	alcool := linkable(t, store, "Alcool", "verre(s)", 0)
	// A measurement with no default_value cannot be linked.
	if err := store.SaveMeasurement(Measurement{Name: "NoDefault", Step: 1, Min: 0, Max: 100}); err != nil {
		t.Fatal(err)
	}
	var noDefault Measurement
	for _, m := range mustMeasurements(t, store) {
		if m.Name == "NoDefault" {
			noDefault = m
		}
	}
	day, _ := store.Day("2026-11-15")
	first := day.Habits[0]
	// Partial fields are rejected.
	partial := first
	partial.DerivedMeasurementID = &alcool.ID
	if err := store.SaveHabit(partial); err == nil {
		t.Fatal("expected partial derivation to fail")
	}
	// Bad op is rejected.
	badOp := first
	badOp.DerivedMeasurementID = &alcool.ID
	badOp.DerivedOp = "~"
	badOp.DerivedThreshold = floatPointer(0)
	if err := store.SaveHabit(badOp); err == nil {
		t.Fatal("expected bad op to fail")
	}
	// Measurement without default_value is rejected.
	noDef := first
	noDef.DerivedMeasurementID = &noDefault.ID
	noDef.DerivedOp = "<="
	noDef.DerivedThreshold = floatPointer(0)
	if err := store.SaveHabit(noDef); err == nil {
		t.Fatal("expected measurement-without-default to fail")
	}
	// Scale measurement without default is rejected; with a default it works.
	scale := Measurement{Name: "Humeur", Kind: KindScale, ScaleValues: []float64{1, 2, 3}}
	if err := store.SaveMeasurement(scale); err != nil {
		t.Fatal(err)
	}
	var humeur Measurement
	if scales, err := store.Scales(); err == nil {
		for _, m := range scales {
			if m.Name == "Humeur" {
				humeur = m
			}
		}
	}
	scaleLink := first
	scaleLink.DerivedMeasurementID = &humeur.ID
	scaleLink.DerivedOp = "=="
	scaleLink.DerivedThreshold = floatPointer(1)
	if err := store.SaveHabit(scaleLink); err == nil {
		t.Fatal("expected scale-without-default link to fail")
	}
	humeur.DefaultValue = floatPointer(1)
	if err := store.SaveMeasurement(humeur); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHabit(scaleLink); err != nil {
		t.Fatalf("expected scale-with-default link to succeed, got %v", err)
	}
	// Revert so later assertions in this test see the numeric link we create below.
	scaleLink.DerivedMeasurementID = nil
	scaleLink.DerivedOp = ""
	scaleLink.DerivedThreshold = nil
	if err := store.SaveHabit(scaleLink); err != nil {
		t.Fatal(err)
	}
	// Valid link succeeds and round-trips.
	ok := first
	ok.DerivedMeasurementID = &alcool.ID
	ok.DerivedOp = "<="
	ok.DerivedThreshold = floatPointer(0)
	if err := store.SaveHabit(ok); err != nil {
		t.Fatalf("expected valid link, got %v", err)
	}
	habits, _ := store.Habits()
	var reloaded Habit
	for _, h := range habits {
		if h.ID == first.ID {
			reloaded = h
		}
	}
	if !reloaded.IsDerived() || reloaded.DerivedOp != "<=" || *reloaded.DerivedThreshold != 0 {
		t.Fatalf("round-trip failed: %+v op=%q thr=%+v", reloaded.DerivedMeasurementID, reloaded.DerivedOp, reloaded.DerivedThreshold)
	}
	// Clear the link.
	clear := reloaded
	clear.DerivedMeasurementID = nil
	clear.DerivedOp = ""
	clear.DerivedThreshold = nil
	if err := store.SaveHabit(clear); err != nil {
		t.Fatal(err)
	}
	habits, _ = store.Habits()
	for _, h := range habits {
		if h.ID == first.ID && h.IsDerived() {
			t.Fatal("expected link cleared")
		}
	}
}

func TestSaveDayComputesDerivedHabits(t *testing.T) {
	store := testStore(t)
	alcool := linkable(t, store, "Alcool", "verre(s)", 0)
	day, _ := store.Day("2026-11-15")
	linked := day.Habits[0]
	other := day.Habits[1]
	linked.DerivedMeasurementID = &alcool.ID
	linked.DerivedOp = "<="
	linked.DerivedThreshold = floatPointer(0)
	if err := store.SaveHabit(linked); err != nil {
		t.Fatal(err)
	}

	// Case 1: explicit value 0 → linked done.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{alcool.ID: floatPointer(0)},
		map[int64]bool{other.ID: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == linked.ID && !h.Done {
			t.Fatalf("expected linked habit done when value=0")
		}
		if h.ID == other.ID && !h.Done {
			t.Fatalf("expected unlinked habit done from posted checkbox")
		}
	}

	// Case 2: value 2 → linked NOT done.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{alcool.ID: floatPointer(2)},
		map[int64]bool{other.ID: true}); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == linked.ID && h.Done {
			t.Fatal("expected linked habit NOT done when value=2")
		}
	}

	// Case 3: blank value → default 0 is stored, linked habit done.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{alcool.ID: nil},
		nil); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == linked.ID && !h.Done {
			t.Fatal("expected linked habit done when value is default 0")
		}
	}

	// Case 4: posted checkbox for a linked habit is ignored (value says no).
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{alcool.ID: floatPointer(5)},
		map[int64]bool{linked.ID: true, other.ID: false}); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == linked.ID && h.Done {
			t.Fatal("expected posted checkbox to be ignored for linked habit")
		}
	}
}

func TestDerivedOperators(t *testing.T) {
	store := testStore(t)
	m := linkable(t, store, "Compteur", "", 0)
	day, _ := store.Day("2026-11-15")
	habit := day.Habits[0]
	cases := []struct {
		op       string
		value    float64
		thresh   float64
		expected bool
	}{
		{"<", 0, 1, true}, {"<", 1, 1, false},
		{"<=", 1, 1, true}, {"<=", 2, 1, false},
		{">", 2, 1, true}, {">", 1, 1, false},
		{">=", 1, 1, true}, {">=", 0, 1, false},
		{"==", 3, 3, true}, {"==", 2, 3, false},
	}
	for _, c := range cases {
		c := c
		t.Run(c.op, func(t *testing.T) {
			linked := habit
			linked.DerivedMeasurementID = &m.ID
			linked.DerivedOp = c.op
			linked.DerivedThreshold = floatPointer(c.thresh)
			if err := store.SaveHabit(linked); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveDay("2026-11-15", "2026-11-15",
				map[int64]*float64{m.ID: floatPointer(c.value)}, nil); err != nil {
				t.Fatal(err)
			}
			got, _ := store.Day("2026-11-15")
			for _, h := range got.Habits {
				if h.ID == linked.ID && h.Done != c.expected {
					t.Fatalf("%s %v %s %v = %v, want %v", "val", c.value, c.op, c.thresh, h.Done, c.expected)
				}
			}
		})
	}
}

func TestHabitLinkedToScale(t *testing.T) {
	store := testStore(t)
	// Create a Fibonacci scale measurement with default 1.
	scale := Measurement{Name: "Productivité", Kind: KindScale,
		ScaleValues:  []float64{1, 2, 3, 5, 8, 13},
		DefaultValue: floatPointer(1)}
	if err := store.SaveMeasurement(scale); err != nil {
		t.Fatalf("save scale: %v", err)
	}
	var prod Measurement
	if scales, err := store.Scales(); err == nil {
		for _, m := range scales {
			if m.Name == "Productivité" {
				prod = m
			}
		}
	}
	if prod.ID == 0 {
		t.Fatal("scale not found")
	}
	// Default must be an allowed scale value.
	offList := prod
	offList.DefaultValue = floatPointer(4)
	if err := store.SaveMeasurement(offList); err == nil {
		t.Fatal("expected off-list default to fail")
	}
	// Link the first seeded habit to productivity: done when value >= 8.
	day, _ := store.Day("2026-11-15")
	habit := day.Habits[0]
	habit.DerivedMeasurementID = &prod.ID
	habit.DerivedOp = ">="
	habit.DerivedThreshold = floatPointer(8)
	if err := store.SaveHabit(habit); err != nil {
		t.Fatalf("save linked habit: %v", err)
	}
	// Blank-day: default 1 applied, 1 >= 8 false.
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == habit.ID && h.Done {
			t.Fatal("blank day with default 1 must not satisfy >= 8")
		}
	}
	// Pick 13: 13 >= 8 true.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{prod.ID: floatPointer(13)}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == habit.ID && !h.Done {
			t.Fatal("productivity 13 must satisfy >= 8")
		}
	}
	// Pick 5: 5 >= 8 false.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{prod.ID: floatPointer(5)}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Day("2026-11-15")
	for _, h := range got.Habits {
		if h.ID == habit.ID && h.Done {
			t.Fatal("productivity 5 must not satisfy >= 8")
		}
	}
}

func TestSeededMeasurementsSaveValidateTrendAndExport(t *testing.T) {
	store := testStore(t)
	sleep := measurementByKey(t, store, "sommeil")
	coffee := measurementByKey(t, store, "cafes")
	if sleep.Step != 0.25 || sleep.Max != 24 || *sleep.TargetMin != 7 || *sleep.TargetMax != 9 || !sleep.Reminder || coffee.Step != 1 || coffee.TargetMin != nil || *coffee.TargetMax != 3 {
		t.Fatalf("unexpected seeds: %+v %+v", sleep, coffee)
	}
	values := map[int64]*float64{sleep.ID: floatPointer(7.25), coffee.ID: floatPointer(0)}
	if err := store.SaveDay("2026-11-15", "2026-11-15", values, nil); err != nil {
		t.Fatal(err)
	}
	day, err := store.Day("2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if len(day.Measurements) != 3 || day.Measurements[0].Value != nil || *day.Measurements[1].Value != 7.25 || *day.Measurements[2].Value != 0 {
		t.Fatalf("measurements not preserved: %+v", day.Measurements)
	}
	trends, err := store.MeasurementValues("2026-11-01", "2026-11-30")
	if err != nil || len(trends) != 2 {
		t.Fatalf("measurements missing from trends: rows=%+v err=%v", trends, err)
	}
	rows, err := store.ExportRows()
	if err != nil || len(rows) != 2 {
		t.Fatalf("legacy export rows: %+v err=%v", rows, err)
	}
	for _, row := range rows {
		if row.SleepHours == nil || *row.SleepHours != 7.25 || row.Coffees == nil || *row.Coffees != 0 {
			t.Fatalf("legacy export row: %+v", row)
		}
	}
	var legacySleep, legacyCoffee sql.NullInt64
	if err := store.db.QueryRow("SELECT sleep_minutes, coffee_count FROM days WHERE date = '2026-11-15'").Scan(&legacySleep, &legacyCoffee); err != nil {
		t.Fatal(err)
	}
	if legacySleep.Int64 != 435 || !legacyCoffee.Valid || legacyCoffee.Int64 != 0 {
		t.Fatalf("legacy mirror not written: %v %v", legacySleep, legacyCoffee)
	}

	for _, bad := range []map[int64]*float64{
		{sleep.ID: floatPointer(7.1)},
		{sleep.ID: floatPointer(24.25)},
		{coffee.ID: floatPointer(21)},
		{coffee.ID: floatPointer(1.5)},
		{9999: floatPointer(1)},
	} {
		if err := store.SaveDay("2026-11-15", "2026-11-15", bad, nil); err == nil {
			t.Fatalf("expected %v to fail", bad)
		}
	}

	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{sleep.ID: nil}, nil); err != nil {
		t.Fatal(err)
	}
	day, _ = store.Day("2026-11-15")
	if day.Measurements[1].Value != nil || day.Measurements[2].Value == nil {
		t.Fatalf("clearing one measurement changed another: %+v", day.Measurements)
	}
	if err := store.db.QueryRow("SELECT sleep_minutes FROM days WHERE date = '2026-11-15'").Scan(&legacySleep); err != nil || legacySleep.Valid {
		t.Fatalf("legacy sleep not cleared: %v %v", legacySleep, err)
	}
}

func TestMeasurementLifecycle(t *testing.T) {
	store := testStore(t)
	weight := Measurement{Name: "Poids élevé", Unit: "kg", Step: 0.1, Min: 30, Max: 200, TargetMax: floatPointer(80)}
	if err := store.SaveMeasurement(weight); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveMeasurement(weight); err != nil {
		t.Fatal(err)
	}
	first := measurementByKey(t, store, "poids-eleve")
	second := measurementByKey(t, store, "poids-eleve-2")
	if first.Reminder || first.Position != 4 || second.Position != 5 {
		t.Fatalf("unexpected new measurements: %+v %+v", first, second)
	}

	for _, bad := range []Measurement{
		{Name: "", Step: 1, Min: 0, Max: 1},
		{Name: "x", Step: 0.3, Min: 0, Max: 1},
		{Name: "x", Step: 1, Min: 5, Max: 5},
		{Name: "x", Step: 1, Min: 0.5, Max: 5},
		{Name: "x", Step: 1, Min: 0, Max: 5, TargetMin: floatPointer(6)},
		{Name: "x", Step: 1, Min: 0, Max: 5, TargetMin: floatPointer(4), TargetMax: floatPointer(3)},
	} {
		if err := store.SaveMeasurement(bad); err == nil {
			t.Fatalf("expected invalid definition to fail: %+v", bad)
		}
	}

	if err := store.SaveDay("2026-11-14", "2026-11-15", map[int64]*float64{first.ID: floatPointer(72.3)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteMeasurement(first.ID); err == nil {
		t.Fatal("expected deleting a measurement with values to fail")
	}
	if err := store.DeleteMeasurement(second.ID); err != nil {
		t.Fatal(err)
	}

	narrowed := first
	narrowed.Step = 1
	if err := store.SaveMeasurement(narrowed); err == nil {
		t.Fatal("expected a precision excluding recorded values to fail")
	}
	narrowed = first
	narrowed.Max = 70
	narrowed.TargetMax = nil
	if err := store.SaveMeasurement(narrowed); err == nil {
		t.Fatal("expected bounds excluding recorded values to fail")
	}

	archived := first
	archived.Archived = true
	if err := store.SaveMeasurement(archived); err != nil {
		t.Fatal(err)
	}
	active, err := store.ActiveMeasurements()
	if err != nil || len(active) != 3 {
		t.Fatalf("archived measurement still active: %+v err=%v", active, err)
	}
	day, err := store.Day("2026-11-14")
	if err != nil || len(day.Measurements) != 4 || !day.Measurements[3].Archived || *day.Measurements[3].Value != 72.3 {
		t.Fatalf("archived value hidden from its day: %+v err=%v", day.Measurements, err)
	}
	if err := store.SaveDay("2026-11-14", "2026-11-15", map[int64]*float64{first.ID: floatPointer(72.5)}, nil); err != nil {
		t.Fatalf("editing an existing archived value failed: %v", err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{first.ID: floatPointer(72.5)}, nil); err == nil {
		t.Fatal("expected a new value for an archived measurement to fail")
	}
	today, _ := store.Day("2026-11-15")
	if len(today.Measurements) != 3 {
		t.Fatalf("archived measurement shown on a day without value: %+v", today.Measurements)
	}
	exported, err := store.MeasurementExportRows()
	if err != nil || len(exported) != 1 || exported[0].Key != "poids-eleve" || exported[0].Value != 72.5 {
		t.Fatalf("archived value missing from export: %+v err=%v", exported, err)
	}

	measurements, _ := store.Measurements()
	if err := store.ReorderMeasurements([]int64{measurements[3].ID, measurements[0].ID, measurements[1].ID, measurements[2].ID}); err != nil {
		t.Fatal(err)
	}
	reordered, _ := store.Measurements()
	if reordered[0].ID != measurements[3].ID || reordered[0].ValueCount != 1 {
		t.Fatalf("unexpected order: %+v", reordered)
	}
	// A subset (Mesures without Échelles) swaps within its own positions.
	if err := store.ReorderMeasurements([]int64{reordered[2].ID, reordered[1].ID}); err != nil {
		t.Fatal(err)
	}
	subset, _ := store.Measurements()
	if subset[0].ID != reordered[0].ID || subset[1].ID != reordered[2].ID || subset[2].ID != reordered[1].ID {
		t.Fatalf("subset reorder moved other rows: %+v", subset)
	}
	for _, bad := range [][]int64{{}, {reordered[0].ID, reordered[0].ID}, {999}} {
		if err := store.ReorderMeasurements(bad); err == nil {
			t.Fatalf("expected order %v to fail", bad)
		}
	}
}

func TestMissingReminderMeasurements(t *testing.T) {
	store := testStore(t)
	sleep := measurementByKey(t, store, "sommeil")
	// "Pas" opts out of the legacy per-measurement reminder; it must still appear
	// under the global reminder introduced in v0.4.0.
	if err := store.SaveMeasurement(Measurement{Name: "Pas", Step: 1, Min: 0, Max: 100000}); err != nil {
		t.Fatal(err)
	}
	archived := measurementByKey(t, store, "sommeil")
	archived.ID = 0
	archived.Name = "Ancienne"
	archived.Key = ""
	archived.Archived = true
	if err := store.SaveMeasurement(archived); err != nil {
		t.Fatal(err)
	}
	missing, err := store.MissingReminderMeasurements("2026-11-15")
	if err != nil || len(missing) != 4 || missing[0] != "Ta journée" || missing[1] != "Sommeil" || missing[2] != "Cafés" || missing[3] != "Pas" {
		t.Fatalf("unexpected missing reminders: %v err=%v", missing, err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15", map[int64]*float64{sleep.ID: floatPointer(8)}, nil); err != nil {
		t.Fatal(err)
	}
	missing, _ = store.MissingReminderMeasurements("2026-11-15")
	if len(missing) != 3 || missing[0] != "Ta journée" || missing[1] != "Cafés" || missing[2] != "Pas" {
		t.Fatalf("unexpected missing reminders after save: %v", missing)
	}
}

func TestMigrationBackfillsLegacySleepAndCoffee(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "praxis.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE habits (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, criterion TEXT NOT NULL DEFAULT '', position INTEGER NOT NULL, active_from TEXT NOT NULL, active_until TEXT, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE days (date TEXT PRIMARY KEY, rating INTEGER, sleep_minutes INTEGER, coffee_count INTEGER, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE habit_values (day_date TEXT NOT NULL REFERENCES days(date) ON DELETE CASCADE, habit_id INTEGER NOT NULL REFERENCES habits(id), done INTEGER NOT NULL, PRIMARY KEY (day_date, habit_id));
INSERT INTO habits (name, position, active_from) VALUES ('Lire', 1, '2026-11-01');
INSERT INTO days (date, rating, sleep_minutes, coffee_count) VALUES
  ('2026-11-12', 5, 435, 2), ('2026-11-13', NULL, NULL, 0), ('2026-11-14', 8, 480, NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for reopen := 0; reopen < 2; reopen++ {
		store, err := OpenStore(dbPath, filepath.Join(dir, "unused.json"), "2026-11-15")
		if err != nil {
			t.Fatal(err)
		}
		rows, err := store.MeasurementExportRows()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range rows {
			got = append(got, row.Date+" "+row.Key+" "+formatNumber(row.Value))
		}
		want := "2026-11-12 note-journee 5|2026-11-12 sommeil 7.25|2026-11-12 cafes 2|2026-11-13 cafes 0|2026-11-14 note-journee 8|2026-11-14 sommeil 8"
		if strings.Join(got, "|") != want {
			t.Fatalf("open %d backfill = %v", reopen+1, got)
		}
		measurements, _ := store.Measurements()
		if len(measurements) != 3 || measurements[0].Key != "note-journee" || measurements[0].Name != "Ta journée" {
			t.Fatalf("open %d seeded %d measurements", reopen+1, len(measurements))
		}
		var ratingColumns, values int
		store.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('days') WHERE name = 'rating'").Scan(&ratingColumns)
		store.db.QueryRow("SELECT COUNT(*) FROM habit_values").Scan(&values)
		if ratingColumns != 0 {
			t.Fatalf("open %d: days.rating still exists", reopen+1)
		}
		if day, _ := store.Day("2026-11-12"); !day.Saved {
			t.Fatalf("open %d: day lost by the days rebuild", reopen+1)
		}
		store.Close()
	}
}

func TestDeletedSeedIsNotRecreated(t *testing.T) {
	dir := t.TempDir()
	seedPath := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(seedPath, []byte(`[{"name":"Lire"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "praxis.db")
	store, err := OpenStore(dbPath, seedPath, "2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	coffee := measurementByKey(t, store, "cafes")
	if err := store.DeleteMeasurement(coffee.ID); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = OpenStore(dbPath, seedPath, "2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	measurements, _ := store.Measurements()
	if len(measurements) != 2 || measurements[1].Key != "sommeil" {
		t.Fatalf("deleted seed was recreated: %+v", measurements)
	}
}

func TestMeasurementKey(t *testing.T) {
	for name, want := range map[string]string{
		"Cafés":              "cafes",
		"  Poids (kg) ":      "poids-kg",
		"Œufs mangés!":       "oeufs-manges",
		"!!!":                "mesure",
		"Fréquence au repos": "frequence-au-repos",
	} {
		if got := measurementKey(name); got != want {
			t.Errorf("measurementKey(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPushSubscriptionsAndDelivery(t *testing.T) {
	store := testStore(t)
	subscription := PushSubscription{Endpoint: "https://push.example/one", P256DH: "key", Auth: "auth"}
	if err := store.UpsertPushSubscription(subscription); err != nil {
		t.Fatal(err)
	}
	subscriptions, err := store.PushSubscriptions()
	if err != nil || len(subscriptions) != 1 {
		t.Fatalf("unexpected subscriptions: %+v err=%v", subscriptions, err)
	}
	if err := store.MarkPushDelivered("2026-11-15", subscriptions[0].ID); err != nil {
		t.Fatal(err)
	}
	delivered, err := store.PushDelivered("2026-11-15", subscriptions[0].ID)
	if err != nil || !delivered {
		t.Fatalf("delivery not recorded: delivered=%v err=%v", delivered, err)
	}
	if err := store.DeletePushSubscription(subscription.Endpoint); err != nil {
		t.Fatal(err)
	}
	subscriptions, err = store.PushSubscriptions()
	if err != nil || len(subscriptions) != 0 {
		t.Fatalf("subscription not deleted: %+v err=%v", subscriptions, err)
	}
}

func TestExportIncludesEmptyDay(t *testing.T) {
	store := testStore(t)
	if err := store.SaveDay("2026-11-14", "2026-11-15", nil, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ExportRows()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Date != "2026-11-14" || rows[0].Habit != "" || rows[0].Done != nil {
		t.Fatalf("empty saved day missing from export: %+v", rows)
	}
}

func TestScaleMeasurement(t *testing.T) {
	store := testStore(t)
	fib := Measurement{
		Name: "Productivité", Kind: KindScale,
		ScaleValues:    []float64{1, 2, 3, 5, 8, 13},
		ScaleDirection: ScaleLower,
		Hint:           "Échelle Fibonacci",
	}
	if err := store.SaveMeasurement(fib); err != nil {
		t.Fatalf("save fibonacci: %v", err)
	}
	loaded := measurementByKey(t, store, "productivite")
	if loaded.Kind != KindScale || len(loaded.ScaleValues) != 6 || loaded.Min != 1 || loaded.Max != 13 || loaded.ScaleDirection != ScaleLower || loaded.Hint != "" {
		t.Fatalf("scale not persisted: %+v", loaded)
	}
	if err := store.SaveMeasurement(Measurement{Name: "Humeur", Kind: KindScale, ScaleValues: []float64{1, 2, 3}}); err != nil {
		t.Fatalf("save neutral scale: %v", err)
	}
	if neutral := measurementByKey(t, store, "humeur"); neutral.ScaleDirection != ScaleNeutral {
		t.Fatalf("new scale direction = %q, want neutral", neutral.ScaleDirection)
	}

	// Rejects invalid scale definitions.
	for _, bad := range []Measurement{
		{Name: "x", Kind: KindScale, ScaleValues: []float64{1}},                                   // too few
		{Name: "x", Kind: KindScale, ScaleValues: []float64{1, 1}},                                // not strictly increasing
		{Name: "x", Kind: KindScale, ScaleValues: []float64{3, 1}},                                // out of order
		{Name: "x", Kind: KindScale, ScaleValues: []float64{1, 2, 3}, ScaleDirection: "sideways"}, // invalid direction
		{Name: "x", Kind: KindScale, ScaleValues: []float64{1, 2, 3}, TargetMin: floatPointer(4)}, // target off-list
	} {
		if err := store.SaveMeasurement(bad); err == nil {
			t.Fatalf("expected invalid scale to fail: %+v", bad)
		}
	}

	// Recording a scale value works for an allowed value and fails for any other.
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{loaded.ID: floatPointer(5)}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDay("2026-11-15", "2026-11-15",
		map[int64]*float64{loaded.ID: floatPointer(4)}, nil); err == nil {
		t.Fatal("expected off-list scale value to fail")
	}

	// A scale list change that excludes a stored value is rejected.
	narrowed := loaded
	narrowed.ScaleValues = []float64{1, 2, 3}
	if err := store.SaveMeasurement(narrowed); err == nil {
		t.Fatal("expected narrowed scale that drops a stored value to fail")
	}

	// A scale list change that keeps every stored value succeeds and persists.
	widened := loaded
	widened.ScaleValues = []float64{1, 2, 3, 5, 8, 13, 21}
	if err := store.SaveMeasurement(widened); err != nil {
		t.Fatalf("widen: %v", err)
	}
	widenedLoaded := measurementByKey(t, store, "productivite")
	if len(widenedLoaded.ScaleValues) != 7 || widenedLoaded.Max != 21 {
		t.Fatalf("widened scale not persisted: %+v", widenedLoaded)
	}

	// Changing the kind of an existing measurement is rejected.
	switched := loaded
	switched.Kind = KindNumeric
	switched.Step = 1
	switched.Min = 1
	switched.Max = 13
	if err := store.SaveMeasurement(switched); err == nil {
		t.Fatal("expected kind change to fail")
	}
}

func TestScaleDirectionMigration(t *testing.T) {
	store := testStore(t)
	if _, err := store.db.Exec("DELETE FROM schema_markers WHERE name = 'scale_direction'"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE measurements SET scale_direction = 'neutral', hint = 'legacy' WHERE kind = 'scale'"); err != nil {
		t.Fatal(err)
	}
	if err := store.migrateMeasurements(); err != nil {
		t.Fatal(err)
	}
	note := measurementByKey(t, store, "note-journee")
	if note.ScaleDirection != ScaleHigher || note.Hint != "" {
		t.Fatalf("existing scale migration failed: %+v", note)
	}
	if _, err := store.db.Exec("UPDATE measurements SET scale_direction = 'lower' WHERE id = ?", note.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.migrateMeasurements(); err != nil {
		t.Fatal(err)
	}
	if got := measurementByKey(t, store, "note-journee").ScaleDirection; got != ScaleLower {
		t.Fatalf("migration reran: direction = %q", got)
	}
}

func TestDayRatingIsOrdinaryScale(t *testing.T) {
	store := testStore(t)

	note, err := store.MeasurementByKey("note-journee")
	if err != nil {
		t.Fatalf("missing note-journee seed: %v", err)
	}
	if note.Kind != KindScale || len(note.ScaleValues) != 6 || note.Name != "Ta journée" || note.ScaleDirection != ScaleHigher || note.Hint != "" {
		t.Fatalf("unexpected note-journee seed: %+v", note)
	}
	list, _ := store.Measurements()
	if len(list) != 3 || list[0].ID != note.ID {
		t.Fatalf("day rating should be listed first like any measurement: %+v", list)
	}

	// Saved through the generic measurement path; an invalid value fails.
	if err := store.SaveDay("2026-11-14", "2026-11-15", map[int64]*float64{note.ID: floatPointer(4)}, nil); err == nil {
		t.Fatal("expected a value outside the scale to fail")
	}
	if err := store.SaveDay("2026-11-14", "2026-11-15", map[int64]*float64{note.ID: floatPointer(8)}, nil); err != nil {
		t.Fatal(err)
	}
	day, _ := store.Day("2026-11-14")
	if v := day.Measurements[0]; v.Key != "note-journee" || v.Value == nil || *v.Value != 8 {
		t.Fatalf("day rating not saved as a scale value: %+v", day.Measurements)
	}

	// Editable, and deletable once it has no values.
	note.Name = "Ma journée"
	if err := store.SaveMeasurement(note); err != nil {
		t.Fatalf("editing the day rating: %v", err)
	}
	if err := store.DeleteMeasurement(note.ID); err == nil {
		t.Fatal("a scale with values must not be deletable")
	}
	if err := store.SaveDay("2026-11-14", "2026-11-15", map[int64]*float64{note.ID: nil}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteMeasurement(note.ID); err != nil {
		t.Fatalf("deleting the empty day rating: %v", err)
	}
}

func TestDayStatusCompleteWhenEveryScaleHasAValue(t *testing.T) {
	store := testStore(t)
	note, _ := store.MeasurementByKey("note-journee")
	if err := store.SaveMeasurement(Measurement{Name: "Productivité", Kind: KindScale, ScaleValues: []float64{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	prod, _ := store.MeasurementByKey("productivite")
	// Both scales exist from the start for this check.
	store.db.Exec("UPDATE measurements SET created_at = '2026-11-01 00:00:00'")
	// 13: no scale, 14: one of two, 15: both.
	for date, values := range map[string]map[int64]*float64{
		"2026-11-13": {},
		"2026-11-14": {note.ID: floatPointer(5)},
		"2026-11-15": {note.ID: floatPointer(5), prod.ID: floatPointer(2)},
	} {
		if err := store.SaveDay(date, "2026-11-15", values, nil); err != nil {
			t.Fatal(err)
		}
	}
	statuses, err := store.DayStatuses("2026-11-12", "2026-11-15")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := statuses["2026-11-12"]; ok || statuses["2026-11-13"].Complete || statuses["2026-11-14"].Complete || !statuses["2026-11-15"].Complete {
		t.Fatalf("unexpected statuses: %+v", statuses)
	}
	// A scale created after a day does not make that day incomplete.
	store.db.Exec("UPDATE measurements SET created_at = '2026-11-15 00:00:00' WHERE id = ?", prod.ID)
	statuses, _ = store.DayStatuses("2026-11-14", "2026-11-14")
	if !statuses["2026-11-14"].Complete {
		t.Fatalf("scale created later should not count: %+v", statuses)
	}
}

func TestMeasurementsSplitByKind(t *testing.T) {
	store := testStore(t)
	// Seed measurements already inserted Sommeil and Cafés (numeric) plus the
	// day rating scale note-journee.
	if err := store.SaveMeasurement(Measurement{Name: "Productivité", Kind: KindScale, ScaleValues: []float64{1, 2, 3, 5, 8, 13}}); err != nil {
		t.Fatal(err)
	}
	numerics, err := store.NumericMeasurements()
	if err != nil {
		t.Fatal(err)
	}
	if len(numerics) != 2 {
		t.Fatalf("NumericMeasurements = %d, want 2 (sommeil + cafés): %+v", len(numerics), numerics)
	}
	for _, m := range numerics {
		if m.Kind != KindNumeric {
			t.Fatalf("NumericMeasurements leaked kind %q: %+v", m.Kind, m)
		}
	}
	scales, err := store.Scales()
	if err != nil {
		t.Fatal(err)
	}
	if len(scales) != 2 || scales[0].Key != "note-journee" || scales[1].Key != "productivite" {
		t.Fatalf("Scales = %+v, want Ta journée then Productivité", scales)
	}
	if all, _ := store.Measurements(); len(all) != len(numerics)+len(scales) {
		t.Fatalf("split and full lists disagree: full=%d numerics=%d scales=%d", len(all), len(numerics), len(scales))
	}
}

func TestExpandScaleRange(t *testing.T) {
	cases := []struct {
		name           string
		min, step, max float64
		want           []float64
		wantErr        bool
	}{
		{"ten integers", 1, 1, 10, []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, false},
		{"fractional step", 0, 0.5, 2, []float64{0, 0.5, 1, 1.5, 2}, false},
		{"uneven step", 0, 0.3, 1, nil, true},
		{"zero step", 0, 0, 10, nil, true},
		{"empty range", 5, 1, 5, nil, true},
		{"too many points", 0, 1, 100, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := expandScaleRange(tc.min, tc.step, tc.max)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("len = %d, want %d: %v", len(got), len(tc.want), got)
			}
			for i, v := range tc.want {
				if got[i] != v {
					t.Fatalf("got[%d] = %v, want %v", i, got[i], v)
				}
			}
		})
	}
}
