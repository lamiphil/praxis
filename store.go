package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Habit struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Criterion   string `json:"criterion"`
	Position    int    `json:"position"`
	ActiveFrom  string `json:"activeFrom"`
	ActiveUntil string `json:"activeUntil"`
	Done        bool   `json:"done"`
	// DerivedMeasurementID links the habit to a numeric measurement. When set,
	// SaveDay computes Done server-side from the measurement's stored value
	// for that date instead of trusting the posted checkbox.
	DerivedMeasurementID *int64 `json:"derivedMeasurementId"`
	// DerivedOp is one of <, <=, >, >=, ==. Only meaningful when linked.
	DerivedOp string `json:"derivedOp"`
	// DerivedThreshold is the right-hand side of the comparison. Only
	// meaningful when linked.
	DerivedThreshold *float64 `json:"derivedThreshold"`
	// ValueCount is the number of recorded values for this habit. Settings
	// pages show it on the archived entries, so Philippe knows what the
	// permanent delete would erase. It is zero for the fallback /api/habits
	// usage where the day page only needs identity + Done.
	ValueCount int `json:"valueCount"`
	// CategoryID is the optional visual group (v0.10.0).
	CategoryID *int64 `json:"categoryId"`
	// Suivi marks a habit that is only tracked: it never enters scores or
	// streaks. Stored inverted as habits.counts so the zero value is a goal.
	Suivi bool `json:"suivi"`
	// Hidden tucks the habit into Journée's "Masqués" drop-down. Visual
	// only: a hidden goal still counts in scores and streaks.
	Hidden bool `json:"hidden"`
	// Period (day, week, month) and Target (times per period) judge a goal.
	Period string `json:"period"`
	Target int    `json:"target"`
	// PeriodDone is set by Day: ticks in the same week or month, that day
	// excluded.
	PeriodDone int `json:"periodDone"`
}

const habitColumns = `h.id, h.name, h.criterion, h.position, h.active_from, COALESCE(h.active_until, ''),
       h.derived_measurement_id, h.derived_op, h.derived_threshold,
       h.category_id, h.counts, h.period, h.target, h.hidden`

func scanHabit(row rowScanner, extra ...any) (Habit, error) {
	var habit Habit
	var derivedID, categoryID sql.NullInt64
	var derivedOp sql.NullString
	var derivedThreshold sql.NullFloat64
	var counts bool
	dest := append([]any{&habit.ID, &habit.Name, &habit.Criterion, &habit.Position, &habit.ActiveFrom, &habit.ActiveUntil,
		&derivedID, &derivedOp, &derivedThreshold, &categoryID, &counts, &habit.Period, &habit.Target, &habit.Hidden}, extra...)
	if err := row.Scan(dest...); err != nil {
		return habit, err
	}
	habit.Suivi = !counts
	habit.DerivedMeasurementID = scanNullableID(derivedID)
	habit.CategoryID = scanNullableID(categoryID)
	if derivedOp.Valid {
		habit.DerivedOp = derivedOp.String
	}
	if derivedThreshold.Valid {
		v := derivedThreshold.Float64
		habit.DerivedThreshold = &v
	}
	return habit, nil
}

// IsDerived reports whether the habit is linked to a measurement.
func (h Habit) IsDerived() bool { return h.DerivedMeasurementID != nil }

// LinkedMeasurementID returns the linked id or 0 when the habit is not
// linked. Templates use it to pick the selected <option>.
func (h Habit) LinkedMeasurementID() int64 {
	if h.DerivedMeasurementID == nil {
		return 0
	}
	return *h.DerivedMeasurementID
}

// DerivedThresholdDisplay returns the threshold rendered for HTML attributes.
func (h Habit) DerivedThresholdDisplay() string {
	if h.DerivedThreshold == nil {
		return ""
	}
	return formatNumber(*h.DerivedThreshold)
}

// derivedOps lists the allowed comparison operators stored verbatim.
var derivedOps = map[string]bool{"<": true, "<=": true, ">": true, ">=": true, "==": true}

func evaluateDerived(op string, value, threshold float64) bool {
	switch op {
	case "<":
		return value < threshold
	case "<=":
		return value <= threshold
	case ">":
		return value > threshold
	case ">=":
		return value >= threshold
	case "==":
		return value == threshold
	}
	return false
}

type Day struct {
	Date         string
	Saved        bool
	Habits       []Habit
	Measurements []DayMeasurement
}

// DayStatus: Complete means every scale that existed on that day has a value.
// Goals and GoalsDone count the daily goals active that day (suivis and
// weekly or monthly goals excluded).
type DayStatus struct {
	Saved     bool
	Complete  bool
	Goals     int
	GoalsDone int
}

type ExportRow struct {
	Date       string
	Habit      string
	Category   string
	Counts     *bool
	Period     string
	Target     int
	Done       *bool
	SleepHours *float64
	Coffees    *float64
}

type PushSubscription struct {
	ID       int64
	Endpoint string
	P256DH   string
	Auth     string
}

type seedHabit struct {
	Name       string `json:"name"`
	Criterion  string `json:"criterion"`
	ActiveFrom string `json:"active_from"`
}

func OpenStore(dbPath, seedPath, today string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure sqlite: %w", err)
		}
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.seed(seedPath, today); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS habits (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    criterion TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL,
    active_from TEXT NOT NULL,
    active_until TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (active_until IS NULL OR active_until >= active_from)
);
CREATE TABLE IF NOT EXISTS days (
    date TEXT PRIMARY KEY,
    sleep_minutes INTEGER,
    coffee_count INTEGER,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (sleep_minutes IS NULL OR (sleep_minutes BETWEEN 0 AND 1440 AND sleep_minutes % 15 = 0)),
    CHECK (coffee_count IS NULL OR coffee_count BETWEEN 0 AND 20)
);
CREATE TABLE IF NOT EXISTS habit_values (
    day_date TEXT NOT NULL REFERENCES days(date) ON DELETE CASCADE,
    habit_id INTEGER NOT NULL REFERENCES habits(id),
    done INTEGER NOT NULL CHECK (done IN (0, 1)),
    PRIMARY KEY (day_date, habit_id)
);
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    endpoint TEXT NOT NULL UNIQUE,
    p256dh TEXT NOT NULL,
    auth TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS push_deliveries (
    day_date TEXT NOT NULL,
    subscription_id INTEGER NOT NULL REFERENCES push_subscriptions(id) ON DELETE CASCADE,
    sent_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (day_date, subscription_id)
);`
	if _, err := s.db.Exec(schema + categorySchema); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	for _, migration := range []struct {
		table, name, sql string
	}{
		{"days", "sleep_minutes", "ALTER TABLE days ADD COLUMN sleep_minutes INTEGER CHECK (sleep_minutes IS NULL OR (sleep_minutes BETWEEN 0 AND 1440 AND sleep_minutes % 15 = 0))"},
		{"days", "coffee_count", "ALTER TABLE days ADD COLUMN coffee_count INTEGER CHECK (coffee_count IS NULL OR coffee_count BETWEEN 0 AND 20)"},
		// v0.8.0: habits can be derived from a numeric measurement with an
		// operator and threshold. All three stay NULL for ordinary habits.
		{"habits", "derived_measurement_id", "ALTER TABLE habits ADD COLUMN derived_measurement_id INTEGER REFERENCES measurements(id)"},
		{"habits", "derived_op", "ALTER TABLE habits ADD COLUMN derived_op TEXT"},
		{"habits", "derived_threshold", "ALTER TABLE habits ADD COLUMN derived_threshold REAL"},
		// v0.10.0: categories, suivis (counts = 0) and weekly or monthly
		// goals. The defaults keep every existing habit a daily goal, and
		// older images ignore the columns.
		{"habits", "category_id", "ALTER TABLE habits ADD COLUMN category_id INTEGER REFERENCES categories(id)"},
		{"habits", "counts", "ALTER TABLE habits ADD COLUMN counts INTEGER NOT NULL DEFAULT 1 CHECK (counts IN (0, 1))"},
		{"habits", "period", "ALTER TABLE habits ADD COLUMN period TEXT NOT NULL DEFAULT 'day' CHECK (period IN ('day', 'week', 'month'))"},
		{"habits", "target", "ALTER TABLE habits ADD COLUMN target INTEGER NOT NULL DEFAULT 1 CHECK (target BETWEEN 1 AND 31)"},
		// v0.11.0: hidden items sit in a drop-down on Journée.
		{"habits", "hidden", "ALTER TABLE habits ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1))"},
	} {
		var exists int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", migration.table, migration.name).Scan(&exists); err != nil {
			return fmt.Errorf("inspect database schema: %w", err)
		}
		if exists == 0 {
			if _, err := s.db.Exec(migration.sql); err != nil {
				return fmt.Errorf("add %s: %w", migration.name, err)
			}
		}
	}
	if err := s.migrateMeasurements(); err != nil {
		return err
	}
	if _, err := s.db.Exec(objectiveSchema); err != nil {
		return fmt.Errorf("migrate objectives: %w", err)
	}
	return nil
}

func (s *Store) seed(path, today string) error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM habits").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read seed file: %w", err)
	}
	var habits []seedHabit
	if err := json.Unmarshal(data, &habits); err != nil {
		return fmt.Errorf("parse seed file: %w", err)
	}
	if len(habits) == 0 {
		return errors.New("seed file must contain at least one habit")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, habit := range habits {
		name := strings.TrimSpace(habit.Name)
		if name == "" {
			return fmt.Errorf("seed habit %d has no name", i+1)
		}
		activeFrom := habit.ActiveFrom
		if activeFrom == "" {
			activeFrom = today
		}
		if !validISODate(activeFrom) {
			return fmt.Errorf("seed habit %q has invalid active_from", name)
		}
		if _, err := tx.Exec(
			"INSERT INTO habits (name, criterion, position, active_from) VALUES (?, ?, ?, ?)",
			name, strings.TrimSpace(habit.Criterion), i+1, activeFrom,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Day(date string) (Day, error) {
	day := Day{Date: date}
	var one int
	err := s.db.QueryRow("SELECT 1 FROM days WHERE date = ?", date).Scan(&one)
	switch {
	case err == nil:
		day.Saved = true
	case errors.Is(err, sql.ErrNoRows):
	default:
		return day, err
	}
	if day.Measurements, err = s.dayMeasurements(date); err != nil {
		return day, err
	}

	rows, err := s.db.Query(`
SELECT `+habitColumns+`, COALESCE(v.done, 0)
FROM habits h
LEFT JOIN habit_values v ON v.habit_id = h.id AND v.day_date = ?
WHERE h.active_from <= ? AND (h.active_until IS NULL OR h.active_until >= ?)
ORDER BY h.position, h.id`, date, date, date)
	if err != nil {
		return day, err
	}
	for rows.Next() {
		var done bool
		habit, err := scanHabit(rows, &done)
		if err != nil {
			rows.Close()
			return day, err
		}
		habit.Done = done
		day.Habits = append(day.Habits, habit)
	}
	if err := rows.Close(); err != nil {
		return day, err
	}
	for i, habit := range day.Habits {
		if habit.Suivi || habit.Period == PeriodDay {
			continue
		}
		first, last := periodBounds(date, habit.Period)
		if day.Habits[i].PeriodDone, err = periodDone(s.db, habit.ID, first, last, date); err != nil {
			return day, err
		}
	}
	return day, nil
}

func (s *Store) SaveDay(date, today string, values map[int64]*float64, doneIDs map[int64]bool) error {
	if !validISODate(date) || date > today {
		return errors.New("invalid day date")
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`
SELECT id, derived_measurement_id, derived_op, derived_threshold FROM habits
WHERE active_from <= ? AND (active_until IS NULL OR active_until >= ?)
ORDER BY position, id`, date, date)
	if err != nil {
		return err
	}
	var activeIDs []int64
	active := make(map[int64]bool)
	derived := make(map[int64]Habit)
	for rows.Next() {
		var id int64
		var derivedID sql.NullInt64
		var derivedOp sql.NullString
		var derivedThreshold sql.NullFloat64
		if err := rows.Scan(&id, &derivedID, &derivedOp, &derivedThreshold); err != nil {
			rows.Close()
			return err
		}
		activeIDs = append(activeIDs, id)
		active[id] = true
		if derivedID.Valid && derivedOp.Valid && derivedThreshold.Valid {
			mid := derivedID.Int64
			thr := derivedThreshold.Float64
			derived[id] = Habit{
				ID:                   id,
				DerivedMeasurementID: &mid,
				DerivedOp:            derivedOp.String,
				DerivedThreshold:     &thr,
			}
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for id := range doneIDs {
		if !active[id] {
			return fmt.Errorf("habit %d is not active on %s", id, date)
		}
	}
	// Posted checkboxes are ignored for derived habits: their done value is
	// computed from the measurement after saveDayMeasurements has run.
	for id := range derived {
		delete(doneIDs, id)
	}

	if _, err := tx.Exec(`
INSERT INTO days (date, updated_at) VALUES (?, CURRENT_TIMESTAMP)
ON CONFLICT(date) DO UPDATE SET updated_at = CURRENT_TIMESTAMP`, date); err != nil {
		return err
	}
	if err := saveDayMeasurements(tx, date, values); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM habit_values WHERE day_date = ?", date); err != nil {
		return err
	}
	for _, id := range activeIDs {
		done := doneIDs[id]
		if link, ok := derived[id]; ok {
			computed, err := computeDerivedDone(tx, date, link)
			if err != nil {
				return err
			}
			done = computed
		}
		if _, err := tx.Exec(
			"INSERT INTO habit_values (day_date, habit_id, done) VALUES (?, ?, ?)",
			date, id, done,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// computeDerivedDone reads the measurement's stored value for the given date
// and returns whether the habit is considered done. When no value is stored,
// it falls back to the measurement's default_value (which must exist,
// because validateHabitDerivation enforces it at link time).
func computeDerivedDone(tx *sql.Tx, date string, link Habit) (bool, error) {
	var value sql.NullFloat64
	if err := tx.QueryRow(`SELECT value FROM measurement_values
WHERE measurement_id = ? AND day_date = ?`, *link.DerivedMeasurementID, date).Scan(&value); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if !value.Valid {
		var def sql.NullFloat64
		if err := tx.QueryRow("SELECT default_value FROM measurements WHERE id = ?",
			*link.DerivedMeasurementID).Scan(&def); err != nil {
			return false, err
		}
		if !def.Valid {
			// No stored value and no default: treat as 0 so the habit stays
			// determinate. validateHabitDerivation should have prevented this.
			return evaluateDerived(link.DerivedOp, 0, *link.DerivedThreshold), nil
		}
		value.Float64 = def.Float64
	}
	return evaluateDerived(link.DerivedOp, value.Float64, *link.DerivedThreshold), nil
}

func (s *Store) Habits() ([]Habit, error) {
	rows, err := s.db.Query(`
SELECT ` + habitColumns + `, (SELECT COUNT(*) FROM habit_values v WHERE v.habit_id = h.id)
FROM habits h ORDER BY h.position, h.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var habits []Habit
	for rows.Next() {
		var count int
		habit, err := scanHabit(rows, &count)
		if err != nil {
			return nil, err
		}
		habit.ValueCount = count
		habits = append(habits, habit)
	}
	return habits, rows.Err()
}

// normalizeFrequency keeps a suivi on one tick a day and bounds a goal's
// target to what its period can hold.
func normalizeFrequency(habit *Habit) error {
	if habit.Period == "" {
		habit.Period = PeriodDay
	}
	if !validPeriod(habit.Period) {
		return errors.New("fréquence invalide")
	}
	if habit.Suivi || habit.Period == PeriodDay {
		if habit.Suivi {
			habit.Period = PeriodDay
		}
		habit.Target = 1
		return nil
	}
	if habit.Target < 1 || habit.Target > maxTarget(habit.Period) {
		return errors.New("nombre de fois invalide pour cette fréquence")
	}
	return nil
}

func (s *Store) SaveHabit(habit Habit) error {
	habit.Name = strings.TrimSpace(habit.Name)
	habit.Criterion = strings.TrimSpace(habit.Criterion)
	habit.DerivedOp = strings.TrimSpace(habit.DerivedOp)
	if habit.Name == "" {
		return errors.New("habit name is required")
	}
	if !validISODate(habit.ActiveFrom) {
		return errors.New("invalid active_from date")
	}
	if habit.ActiveUntil != "" {
		if !validISODate(habit.ActiveUntil) || habit.ActiveUntil < habit.ActiveFrom {
			return errors.New("invalid active_until date")
		}
	}
	if err := validateHabitDerivation(s.db, &habit); err != nil {
		return err
	}
	if err := normalizeFrequency(&habit); err != nil {
		return err
	}
	if err := validateCategoryRef(s.db, habit.CategoryID); err != nil {
		return err
	}
	// Keep current position when editing and position is 0 (not provided).
	if habit.Position == 0 && habit.ID != 0 {
		var currentPos int
		err := s.db.QueryRow(`SELECT position FROM habits WHERE id = ?`, habit.ID).Scan(&currentPos)
		if err != nil {
			return fmt.Errorf("could not fetch current position: %w", err)
		}
		habit.Position = currentPos
	}
	// Use NextPosition for new habits when position is 0 or not provided.
	if habit.Position < 1 {
		habit.Position = 1
	}

	var activeUntil any
	if habit.ActiveUntil != "" {
		activeUntil = habit.ActiveUntil
	}
	var (
		derivedID        any
		derivedOp        any
		derivedThreshold any
	)
	if habit.DerivedMeasurementID != nil {
		derivedID = *habit.DerivedMeasurementID
		derivedOp = habit.DerivedOp
		derivedThreshold = *habit.DerivedThreshold
	}
	if habit.ID == 0 {
		_, err := s.db.Exec(`
INSERT INTO habits (name, criterion, position, active_from, active_until,
  derived_measurement_id, derived_op, derived_threshold, category_id, counts, period, target, hidden)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, habit.Name, habit.Criterion, habit.Position, habit.ActiveFrom, activeUntil,
			derivedID, derivedOp, derivedThreshold, nullableID(habit.CategoryID), !habit.Suivi, habit.Period, habit.Target, habit.Hidden)
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var conflictingValues int
	if err := tx.QueryRow(`
SELECT COUNT(*) FROM habit_values
WHERE habit_id = ? AND (day_date < ? OR (? IS NOT NULL AND day_date > ?))`,
		habit.ID, habit.ActiveFrom, activeUntil, activeUntil,
	).Scan(&conflictingValues); err != nil {
		return err
	}
	if conflictingValues > 0 {
		return errors.New("la période exclut des données déjà enregistrées")
	}
	result, err := tx.Exec(`
UPDATE habits SET name = ?, criterion = ?, position = ?, active_from = ?, active_until = ?,
  derived_measurement_id = ?, derived_op = ?, derived_threshold = ?,
  category_id = ?, counts = ?, period = ?, target = ?, hidden = ?
WHERE id = ?`, habit.Name, habit.Criterion, habit.Position, habit.ActiveFrom, activeUntil,
		derivedID, derivedOp, derivedThreshold, nullableID(habit.CategoryID), !habit.Suivi, habit.Period, habit.Target, habit.Hidden, habit.ID)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// validateHabitDerivation accepts either all three derived_* fields empty
// (ordinary habit) or all three set with a valid measurement reference.
func validateHabitDerivation(db *sql.DB, habit *Habit) error {
	has := habit.DerivedMeasurementID != nil
	if !has && habit.DerivedOp == "" && habit.DerivedThreshold == nil {
		return nil
	}
	if habit.DerivedMeasurementID == nil || habit.DerivedOp == "" || habit.DerivedThreshold == nil {
		return errors.New("le lien à une mesure demande la mesure, l’opérateur et le seuil")
	}
	if !derivedOps[habit.DerivedOp] {
		return errors.New("opérateur invalide")
	}
	if !finite(*habit.DerivedThreshold) {
		return errors.New("seuil invalide")
	}
	var (
		kind         string
		archivedAt   sql.NullString
		defaultValue sql.NullFloat64
	)
	err := db.QueryRow("SELECT kind, archived_at, default_value FROM measurements WHERE id = ?",
		*habit.DerivedMeasurementID).Scan(&kind, &archivedAt, &defaultValue)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("mesure liée inconnue")
	}
	if err != nil {
		return err
	}
	if kind != KindNumeric && kind != KindScale {
		return errors.New("type de mesure non liéable")
	}
	if archivedAt.Valid {
		return errors.New("la mesure liée est archivée")
	}
	if !defaultValue.Valid {
		return errors.New("la mesure liée doit avoir une valeur par défaut")
	}
	return nil
}

func (s *Store) ReorderHabits(ids []int64) error { return s.reorder("habits", ids) }

// ArchiveHabit sets active_until to today for the given habit.
// It refuses if the habit's active_from is in the future or if there are
// recorded values after today (which should not happen, since the app
// rejects future days).
func (s *Store) ArchiveHabit(id int64, today string) error {
	if id <= 0 {
		return errors.New("invalid habit id")
	}
	if !validISODate(today) {
		return errors.New("invalid today date")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var activeFrom string
	if err := tx.QueryRow(`SELECT active_from FROM habits WHERE id = ?`, id).Scan(&activeFrom); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sql.ErrNoRows
		}
		return err
	}
	if today < activeFrom {
		return errors.New("la date d’archivage précède la date de début")
	}
	var conflicting int
	if err := tx.QueryRow(`
SELECT COUNT(*) FROM habit_values WHERE habit_id = ? AND day_date > ?`, id, today).Scan(&conflicting); err != nil {
		return err
	}
	if conflicting > 0 {
		return errors.New("la période exclut des données déjà enregistrées")
	}
	result, err := tx.Exec(`UPDATE habits SET active_until = ? WHERE id = ?`, today, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// ReactivateHabit clears active_until. It only extends the active range
// forward, so no recorded value is ever hidden.
func (s *Store) ReactivateHabit(id int64) error {
	if id <= 0 {
		return errors.New("invalid habit id")
	}
	result, err := s.db.Exec(`UPDATE habits SET active_until = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DerivedByNames returns, for each linked measurement id, the name of a
// habit that derives from it (the first one by position + id). Measurements
// without any derived habit are not in the map. Settings pages use it to
// explain why a permanent delete is blocked.
func (s *Store) DerivedByNames() (map[int64]string, error) {
	rows, err := s.db.Query(`
SELECT derived_measurement_id, name
FROM habits
WHERE derived_measurement_id IS NOT NULL
ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if _, seen := out[id]; !seen {
			out[id] = name
		}
	}
	return out, rows.Err()
}

// DeleteHabit removes an archived habit and every recorded value for it.
// It refuses while the habit is still active, so the only way to erase an
// active habit is to archive it first.
func (s *Store) DeleteHabit(id int64) error {
	if id <= 0 {
		return errors.New("invalid habit id")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var activeUntil sql.NullString
	if err := tx.QueryRow("SELECT active_until FROM habits WHERE id = ?", id).Scan(&activeUntil); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sql.ErrNoRows
		}
		return err
	}
	if !activeUntil.Valid || activeUntil.String == "" {
		return errors.New("archive l’habitude avant de la supprimer")
	}
	if name, err := objectiveUser(tx, "habit_id", id); err != nil {
		return err
	} else if name != "" {
		return fmt.Errorf("l’objectif «\u00a0%s\u00a0» compte cette habitude\u00a0: change sa source avant de supprimer", name)
	}
	if _, err := tx.Exec("DELETE FROM habit_values WHERE habit_id = ?", id); err != nil {
		return err
	}
	result, err := tx.Exec("DELETE FROM habits WHERE id = ?", id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// reorder rewrites positions for every row of table; table is a constant name.
func (s *Store) reorder(table string, ids []int64) error {
	if len(ids) == 0 {
		return errors.New("order is empty")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		return err
	}
	if len(ids) != count {
		return errors.New("order is incomplete")
	}
	seen := make(map[int64]bool, len(ids))
	for position, id := range ids {
		if id < 1 || seen[id] {
			return errors.New("order is invalid")
		}
		seen[id] = true
		result, err := tx.Exec("UPDATE "+table+" SET position = ? WHERE id = ?", position+1, id)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("order contains an unknown item")
		}
	}
	return tx.Commit()
}

func (s *Store) DayStatuses(from, until string) (map[string]DayStatus, error) {
	// A scale counts on a day if it is not archived and existed then (or has a
	// value that day anyway, e.g. backfilled).
	rows, err := s.db.Query(`
SELECT d.date, NOT EXISTS (
  SELECT 1 FROM measurements m
  WHERE m.kind = 'scale' AND m.archived_at IS NULL AND DATE(m.created_at) <= d.date
    AND NOT EXISTS (SELECT 1 FROM measurement_values v WHERE v.measurement_id = m.id AND v.day_date = d.date)),
  (SELECT COUNT(*) FROM habits h WHERE h.counts = 1 AND h.period = 'day'
     AND h.active_from <= d.date AND (h.active_until IS NULL OR h.active_until >= d.date)),
  (SELECT COUNT(*) FROM habit_values v JOIN habits h ON h.id = v.habit_id
     WHERE v.day_date = d.date AND v.done = 1 AND h.counts = 1 AND h.period = 'day')
FROM days d WHERE d.date >= ? AND d.date <= ? ORDER BY d.date`, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statuses := make(map[string]DayStatus)
	for rows.Next() {
		var date string
		status := DayStatus{Saved: true}
		if err := rows.Scan(&date, &status.Complete, &status.Goals, &status.GoalsDone); err != nil {
			return nil, err
		}
		statuses[date] = status
	}
	return statuses, rows.Err()
}

// ExportRows keeps the historical /export.csv shape; sleep and coffee come
// from the generic "sommeil" and "cafes" measurements.
func (s *Store) ExportRows() ([]ExportRow, error) {
	rows, err := s.db.Query(`
SELECT d.date, COALESCE(h.name, ''), COALESCE(c.name, ''), h.counts, COALESCE(h.period, ''), COALESCE(h.target, 0), v.done,
       (SELECT mv.value FROM measurement_values mv JOIN measurements m ON m.id = mv.measurement_id
        WHERE m.key = 'sommeil' AND mv.day_date = d.date),
       (SELECT mv.value FROM measurement_values mv JOIN measurements m ON m.id = mv.measurement_id
        WHERE m.key = 'cafes' AND mv.day_date = d.date)
FROM days d
LEFT JOIN habit_values v ON v.day_date = d.date
LEFT JOIN habits h ON h.id = v.habit_id
LEFT JOIN categories c ON c.id = h.category_id
ORDER BY d.date, h.position, h.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ExportRow
	for rows.Next() {
		var row ExportRow
		var sleep, coffee sql.NullFloat64
		var done, counts sql.NullBool
		if err := rows.Scan(&row.Date, &row.Habit, &row.Category, &counts, &row.Period, &row.Target, &done, &sleep, &coffee); err != nil {
			return nil, err
		}
		if counts.Valid {
			value := counts.Bool
			row.Counts = &value
		}
		if done.Valid {
			value := done.Bool
			row.Done = &value
		}
		if sleep.Valid {
			row.SleepHours = &sleep.Float64
		}
		if coffee.Valid {
			row.Coffees = &coffee.Float64
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Store) UpsertPushSubscription(subscription PushSubscription) error {
	if subscription.Endpoint == "" || subscription.P256DH == "" || subscription.Auth == "" {
		return errors.New("invalid push subscription")
	}
	_, err := s.db.Exec(`
INSERT INTO push_subscriptions (endpoint, p256dh, auth) VALUES (?, ?, ?)
ON CONFLICT(endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth, updated_at = CURRENT_TIMESTAMP`,
		subscription.Endpoint, subscription.P256DH, subscription.Auth)
	return err
}

func (s *Store) DeletePushSubscription(endpoint string) error {
	_, err := s.db.Exec("DELETE FROM push_subscriptions WHERE endpoint = ?", endpoint)
	return err
}

func (s *Store) PushSubscriptions() ([]PushSubscription, error) {
	rows, err := s.db.Query("SELECT id, endpoint, p256dh, auth FROM push_subscriptions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []PushSubscription
	for rows.Next() {
		var subscription PushSubscription
		if err := rows.Scan(&subscription.ID, &subscription.Endpoint, &subscription.P256DH, &subscription.Auth); err != nil {
			return nil, err
		}
		result = append(result, subscription)
	}
	return result, rows.Err()
}

func (s *Store) PushDelivered(date string, subscriptionID int64) (bool, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM push_deliveries WHERE day_date = ? AND subscription_id = ?", date, subscriptionID).Scan(&count)
	return count > 0, err
}

func (s *Store) MarkPushDelivered(date string, subscriptionID int64) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO push_deliveries (day_date, subscription_id) VALUES (?, ?)", date, subscriptionID)
	return err
}

func validISODate(value string) bool {
	parsed, err := time.Parse("2006-01-02", value)
	return err == nil && parsed.Format("2006-01-02") == value
}
