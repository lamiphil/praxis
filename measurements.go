package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// MeasurementKind distinguishes a numeric measurement (continuous, Min..Max with Step)
// from a scale measurement (one value from an ordered fixed list, like Fibonacci 1,2,3,5,8,13).
// Scale values are still stored as REAL in measurement_values so averages, targets, trends
// and the Grafana dashboards keep working without special cases.
const (
	KindNumeric = "numeric"
	KindScale   = "scale"

	ScaleNeutral = "neutral"
	ScaleHigher  = "higher"
	ScaleLower   = "lower"
)

// Measurement is a user-defined daily value. Numeric values must be a multiple of
// Step between Min and Max. Scale values must appear in ScaleValues verbatim.
type Measurement struct {
	ID             int64
	Key            string
	Name           string
	Unit           string
	Kind           string
	ScaleValues    []float64
	ScaleDirection string
	Step           float64
	Min            float64
	Max            float64
	TargetMin      *float64
	TargetMax      *float64
	// DefaultValue is written to measurement_values on SaveDay when the posted
	// value is blank, and rendered as the HTML placeholder on the Journée
	// input. nil keeps the historical behavior (blank means unknown).
	DefaultValue *float64
	Hint         string
	Position     int
	Reminder     bool
	Archived     bool
	ValueCount   int
	// CategoryID is the optional visual group (v0.10.0).
	CategoryID *int64
	// Hidden tucks the measurement into Journée's "Masqués" drop-down.
	Hidden bool
}

// IsScale reports whether the measurement is a scale measurement.
func (m Measurement) IsScale() bool { return m.Kind == KindScale }

type DayMeasurement struct {
	Measurement
	Value *float64
}

type MeasurementValue struct {
	Date          string
	MeasurementID int64
	Value         float64
}

type MeasurementExportRow struct {
	Date  string
	Key   string
	Name  string
	Unit  string
	Value float64
}

var allowedSteps = []float64{1, 0.5, 0.25, 0.1, 0.01}

// A scale measurement must list between 2 and 20 ascending distinct finite values.
const (
	minScalePoints = 2
	maxScalePoints = 20
)

const measurementColumns = `m.id, m.key, m.name, m.unit, m.kind,
       COALESCE(m.scale_values, ''), COALESCE(m.scale_direction, 'neutral'), m.step, m.min_value, m.max_value,
       m.target_min, m.target_max, m.default_value, m.hint, m.position, m.reminder, m.archived_at IS NOT NULL,
       m.category_id, m.hidden`

const measurementSchema = `
CREATE TABLE IF NOT EXISTS measurements (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    key TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    unit TEXT NOT NULL DEFAULT '',
    step REAL NOT NULL CHECK (step > 0),
    min_value REAL NOT NULL,
    max_value REAL NOT NULL,
    target_min REAL,
    target_max REAL,
    hint TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL,
    reminder INTEGER NOT NULL DEFAULT 0 CHECK (reminder IN (0, 1)),
    archived_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    kind TEXT NOT NULL DEFAULT 'numeric' CHECK (kind IN ('numeric', 'scale')),
    scale_values TEXT,
    scale_direction TEXT NOT NULL DEFAULT 'neutral' CHECK (scale_direction IN ('neutral', 'higher', 'lower')),
    CHECK (min_value < max_value),
    CHECK (kind = 'numeric' OR scale_values IS NOT NULL)
);
CREATE TABLE IF NOT EXISTS measurement_values (
    day_date TEXT NOT NULL REFERENCES days(date) ON DELETE CASCADE,
    measurement_id INTEGER NOT NULL REFERENCES measurements(id),
    value REAL NOT NULL,
    PRIMARY KEY (day_date, measurement_id)
);
CREATE INDEX IF NOT EXISTS measurement_values_by_measurement ON measurement_values(measurement_id, day_date);
CREATE TABLE IF NOT EXISTS schema_markers (
    name TEXT PRIMARY KEY,
    applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);`

// Legacy day columns stay in days so a rollback to v0.5.x keeps reading sleep,
// coffee. They mirror the "sommeil" and "cafes" values. The day rating used to
// live in days.rating; since v0.9.0 it is the ordinary "note-journee" scale.
const legacyBackfill = `
INSERT OR IGNORE INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.sleep_minutes / 60.0 FROM days d JOIN measurements m ON m.key = 'sommeil'
WHERE d.sleep_minutes IS NOT NULL;
INSERT OR IGNORE INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.coffee_count FROM days d JOIN measurements m ON m.key = 'cafes'
WHERE d.coffee_count IS NOT NULL;`

const legacyMirror = `
UPDATE days SET
  sleep_minutes = (
    SELECT CAST(ROUND(v.value * 60) AS INTEGER)
    FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
    WHERE m.key = 'sommeil' AND v.day_date = days.date AND v.value BETWEEN 0 AND 24
      AND ABS(v.value * 60 - ROUND(v.value * 60)) < 1e-6
      AND CAST(ROUND(v.value * 60) AS INTEGER) % 15 = 0),
  coffee_count = (
    SELECT CAST(v.value AS INTEGER)
    FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
    WHERE m.key = 'cafes' AND v.day_date = days.date AND v.value BETWEEN 0 AND 20
      AND v.value = CAST(v.value AS INTEGER))
WHERE date = ?`

func (s *Store) migrateMeasurements() error {
	if _, err := s.db.Exec(measurementSchema); err != nil {
		return fmt.Errorf("migrate measurements: %w", err)
	}
	// Additive migrations for v0.6.0: kind + scale_values. Older rows default
	// to numeric so v0.5.x data keeps validating.
	for _, migration := range []struct{ name, sql string }{
		{"kind", "ALTER TABLE measurements ADD COLUMN kind TEXT NOT NULL DEFAULT 'numeric' CHECK (kind IN ('numeric', 'scale'))"},
		{"scale_values", "ALTER TABLE measurements ADD COLUMN scale_values TEXT"},
		// v0.15.0: optional semantic direction for scale value tints.
		{"scale_direction", "ALTER TABLE measurements ADD COLUMN scale_direction TEXT NOT NULL DEFAULT 'neutral' CHECK (scale_direction IN ('neutral', 'higher', 'lower'))"},
		// v0.8.0: optional default value, saved on blank input and rendered
		// as the Journée placeholder. Older images ignore the column.
		{"default_value", "ALTER TABLE measurements ADD COLUMN default_value REAL"},
		// v0.10.0: optional category, shared with habits.
		{"category_id", "ALTER TABLE measurements ADD COLUMN category_id INTEGER REFERENCES categories(id)"},
		// v0.11.0: hidden items sit in a drop-down on Journée.
		{"hidden", "ALTER TABLE measurements ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1))"},
	} {
		var exists int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('measurements') WHERE name = ?", migration.name).Scan(&exists); err != nil {
			return fmt.Errorf("inspect measurements schema: %w", err)
		}
		if exists == 0 {
			if _, err := s.db.Exec(migration.sql); err != nil {
				return fmt.Errorf("add measurement %s: %w", migration.name, err)
			}
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var directionMigrated int
	if err := tx.QueryRow("SELECT COUNT(*) FROM schema_markers WHERE name = 'scale_direction'").Scan(&directionMigrated); err != nil {
		return err
	}
	if directionMigrated == 0 {
		if _, err := tx.Exec("UPDATE measurements SET scale_direction = 'higher', hint = '' WHERE kind = 'scale'"); err != nil {
			return fmt.Errorf("migrate scale direction: %w", err)
		}
		if _, err := tx.Exec("INSERT INTO schema_markers (name) VALUES ('scale_direction')"); err != nil {
			return err
		}
	}
	var seeded int
	if err := tx.QueryRow("SELECT COUNT(*) FROM schema_markers WHERE name = 'seed_measurements'").Scan(&seeded); err != nil {
		return err
	}
	if seeded == 0 {
		seven, nine, three := 7.0, 9.0, 3.0
		for _, m := range []Measurement{
			{Key: "sommeil", Name: "Sommeil", Unit: "h", Step: 0.25, Min: 0, Max: 24, TargetMin: &seven, TargetMax: &nine, Hint: "Sommeil de nuit, attribué au jour du réveil.", Reminder: true},
			{Key: "cafes", Name: "Cafés", Unit: "café(s)", Step: 1, Min: 0, Max: 20, TargetMax: &three, Hint: "Une boisson au café caféinée compte pour une.", Reminder: true},
		} {
			if _, err := tx.Exec(`
INSERT OR IGNORE INTO measurements (key, name, unit, step, min_value, max_value, target_min, target_max, hint, position, reminder)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM measurements), ?)`,
				m.Key, m.Name, m.Unit, m.Step, m.Min, m.Max, nullableFloat(m.TargetMin), nullableFloat(m.TargetMax), m.Hint, m.Reminder); err != nil {
				return fmt.Errorf("seed measurements: %w", err)
			}
		}
		if _, err := tx.Exec("INSERT INTO schema_markers (name) VALUES ('seed_measurements')"); err != nil {
			return err
		}
	}
	// v0.6.0: seed the "note-journee" scale for the day rating. Since v0.9.0
	// it is an ordinary scale the user can edit, reorder, archive or delete.
	var ratingSeeded int
	if err := tx.QueryRow("SELECT COUNT(*) FROM schema_markers WHERE name = 'seed_note_journee'").Scan(&ratingSeeded); err != nil {
		return err
	}
	if ratingSeeded == 0 {
		scale := []float64{1, 2, 3, 5, 8, 13}
		encoded, err := encodeScaleValues(scale)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`
INSERT OR IGNORE INTO measurements (key, name, unit, kind, scale_values, scale_direction, step, min_value, max_value, hint, position, reminder)
VALUES ('note-journee', 'Ta journée', '', 'scale', ?, 'higher', 1, 1, 13, '',
        (SELECT COALESCE(MAX(position), 0) + 1 FROM measurements), 0)`, encoded); err != nil {
			return fmt.Errorf("seed note-journee measurement: %w", err)
		}
		if _, err := tx.Exec("INSERT INTO schema_markers (name) VALUES ('seed_note_journee')"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(legacyBackfill); err != nil {
		return fmt.Errorf("backfill measurements: %w", err)
	}
	if err := ratingAsScale(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.dropDayRating()
}

// ratingAsScale (v0.9.0) turns the day rating into an ordinary scale: every
// days.rating value is copied into the "note-journee" scale, which is renamed
// "Ta journée" and moved first. Runs once; dropDayRating then removes the column.
func ratingAsScale(tx *sql.Tx) error {
	var done int
	if err := tx.QueryRow("SELECT COUNT(*) FROM schema_markers WHERE name = 'rating_as_scale'").Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	var hasRating int
	if err := tx.QueryRow("SELECT COUNT(*) FROM pragma_table_info('days') WHERE name = 'rating'").Scan(&hasRating); err != nil {
		return err
	}
	if hasRating > 0 {
		if _, err := tx.Exec(`
INSERT INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.rating FROM days d JOIN measurements m ON m.key = 'note-journee'
WHERE d.rating IS NOT NULL
ON CONFLICT(day_date, measurement_id) DO UPDATE SET value = excluded.value`); err != nil {
			return fmt.Errorf("copy day ratings: %w", err)
		}
	}
	for _, stmt := range []string{
		"UPDATE measurements SET name = 'Ta journée' WHERE key = 'note-journee' AND name = 'Note de la journée'",
		"UPDATE measurements SET position = position + 1 WHERE key <> 'note-journee'",
		"UPDATE measurements SET position = (SELECT COALESCE(MIN(position), 2) - 1 FROM measurements WHERE key <> 'note-journee') WHERE key = 'note-journee'",
		"INSERT INTO schema_markers (name) VALUES ('rating_as_scale')",
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("rating as scale: %w", err)
		}
	}
	return nil
}

// dropDayRating rebuilds days without the rating column. SQLite cannot drop
// it in place because a table CHECK uses it. Foreign keys are off during the
// rebuild so dropping the old table does not cascade into habit and
// measurement values; the store has a single connection, so the pragma
// applies to the statements below.
func (s *Store) dropDayRating() error {
	var hasRating int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('days') WHERE name = 'rating'").Scan(&hasRating); err != nil {
		return err
	}
	if hasRating == 0 {
		return nil
	}
	if _, err := s.db.Exec("PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer s.db.Exec("PRAGMA foreign_keys = ON")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`CREATE TABLE days_new (
    date TEXT PRIMARY KEY,
    sleep_minutes INTEGER,
    coffee_count INTEGER,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (sleep_minutes IS NULL OR (sleep_minutes BETWEEN 0 AND 1440 AND sleep_minutes % 15 = 0)),
    CHECK (coffee_count IS NULL OR coffee_count BETWEEN 0 AND 20)
)`,
		"INSERT INTO days_new (date, sleep_minutes, coffee_count, updated_at) SELECT date, sleep_minutes, coffee_count, updated_at FROM days",
		"DROP TABLE days",
		"ALTER TABLE days_new RENAME TO days",
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("drop days.rating: %w", err)
		}
	}
	var broken int
	if err := tx.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&broken); err != nil {
		return err
	}
	if broken > 0 {
		return fmt.Errorf("drop days.rating: %d broken foreign keys", broken)
	}
	return tx.Commit()
}

type rowScanner interface{ Scan(...any) error }

func scanMeasurement(row rowScanner, extra ...any) (Measurement, error) {
	var m Measurement
	var targetMin, targetMax, defaultValue sql.NullFloat64
	var categoryID sql.NullInt64
	var scaleValues string
	dest := append([]any{&m.ID, &m.Key, &m.Name, &m.Unit, &m.Kind, &scaleValues, &m.ScaleDirection,
		&m.Step, &m.Min, &m.Max,
		&targetMin, &targetMax, &defaultValue, &m.Hint, &m.Position, &m.Reminder, &m.Archived, &categoryID, &m.Hidden}, extra...)
	if err := row.Scan(dest...); err != nil {
		return m, err
	}
	m.CategoryID = scanNullableID(categoryID)
	if targetMin.Valid {
		m.TargetMin = &targetMin.Float64
	}
	if targetMax.Valid {
		m.TargetMax = &targetMax.Float64
	}
	if defaultValue.Valid {
		m.DefaultValue = &defaultValue.Float64
	}
	if m.Kind == "" {
		m.Kind = KindNumeric
	}
	if m.ScaleDirection == "" {
		m.ScaleDirection = ScaleNeutral
	}
	if scaleValues != "" {
		values, err := decodeScaleValues(scaleValues)
		if err != nil {
			return m, fmt.Errorf("mesure %s: %w", m.Key, err)
		}
		m.ScaleValues = values
	}
	return m, nil
}

// Measurements returns every user-editable definition, archived ones included,
// in display order.
func (s *Store) Measurements() ([]Measurement, error) {
	return s.measurementsFiltered("")
}

// NumericMeasurements returns user-editable numeric definitions in display
// order. Scale rows are excluded.
func (s *Store) NumericMeasurements() ([]Measurement, error) {
	return s.measurementsFiltered(KindNumeric)
}

// LinkableMeasurements returns every user-editable measurement (numeric or
// scale) in display order. Callers still have to
// filter out archived rows and rows without a default_value before offering
// them as habit-link candidates.
func (s *Store) LinkableMeasurements() ([]Measurement, error) {
	return s.measurementsFiltered("")
}

// Scales returns user-editable scale definitions in display order. Numeric
// rows are excluded.
func (s *Store) Scales() ([]Measurement, error) {
	return s.measurementsFiltered(KindScale)
}

func (s *Store) measurementsFiltered(kind string) ([]Measurement, error) {
	var args []any
	query := `SELECT ` + measurementColumns + `,
       (SELECT COUNT(*) FROM measurement_values v WHERE v.measurement_id = m.id)
FROM measurements m`
	if kind != "" {
		query += ` WHERE m.kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY m.position, m.id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Measurement
	for rows.Next() {
		var count int
		m, err := scanMeasurement(rows, &count)
		if err != nil {
			return nil, err
		}
		m.ValueCount = count
		result = append(result, m)
	}
	return result, rows.Err()
}

// ActiveMeasurements returns non-archived user-editable definitions in display order.
func (s *Store) ActiveMeasurements() ([]Measurement, error) {
	rows, err := s.db.Query(`SELECT ` + measurementColumns + `
FROM measurements m WHERE m.archived_at IS NULL
ORDER BY m.position, m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Measurement
	for rows.Next() {
		m, err := scanMeasurement(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

// MeasurementByKey returns a single measurement row by key.
// Returns sql.ErrNoRows if the row does not exist.
func (s *Store) MeasurementByKey(key string) (Measurement, error) {
	return scanMeasurement(s.db.QueryRow(`SELECT `+measurementColumns+` FROM measurements m WHERE m.key = ?`, key))
}

// dayMeasurements lists active definitions plus archived ones holding a value
// on date, so editing an old day never hides recorded data.
func (s *Store) dayMeasurements(date string) ([]DayMeasurement, error) {
	rows, err := s.db.Query(`SELECT `+measurementColumns+`, v.value
FROM measurements m
LEFT JOIN measurement_values v ON v.measurement_id = m.id AND v.day_date = ?
WHERE m.archived_at IS NULL OR v.value IS NOT NULL
ORDER BY m.position, m.id`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []DayMeasurement
	for rows.Next() {
		var value sql.NullFloat64
		m, err := scanMeasurement(rows, &value)
		if err != nil {
			return nil, err
		}
		item := DayMeasurement{Measurement: m}
		if value.Valid {
			item.Value = &value.Float64
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// saveDayMeasurements writes submitted values inside the SaveDay transaction.
// A nil value clears the measurement for that date; omitted ids are untouched.
func saveDayMeasurements(tx *sql.Tx, date string, values map[int64]*float64) error {
	for id, value := range values {
		m, err := scanMeasurement(tx.QueryRow(`SELECT `+measurementColumns+` FROM measurements m WHERE m.id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("mesure %d inconnue", id)
		}
		if err != nil {
			return err
		}
		if m.Archived {
			var existing int
			if err := tx.QueryRow("SELECT COUNT(*) FROM measurement_values WHERE measurement_id = ? AND day_date = ?", id, date).Scan(&existing); err != nil {
				return err
			}
			if existing == 0 {
				return fmt.Errorf("la mesure %s est archivée", m.Name)
			}
		}
		if value == nil {
			if m.DefaultValue != nil {
				// Blank on a saved day stores the default, so Journée's
				// pre-filled placeholder survives an empty submission and
				// linked habits can always derive from a definite value.
				defaultValue := *m.DefaultValue
				value = &defaultValue
			} else {
				if _, err := tx.Exec("DELETE FROM measurement_values WHERE measurement_id = ? AND day_date = ?", id, date); err != nil {
					return err
				}
				continue
			}
		}
		if !m.ValidValue(*value) {
			return fmt.Errorf("valeur invalide pour %s", m.Name)
		}
		if _, err := tx.Exec(`
INSERT INTO measurement_values (day_date, measurement_id, value) VALUES (?, ?, ?)
ON CONFLICT(day_date, measurement_id) DO UPDATE SET value = excluded.value`, date, id, *value); err != nil {
			return err
		}
	}
	_, err := tx.Exec(legacyMirror, date)
	return err
}

func (s *Store) SaveMeasurement(m Measurement) error {
	m.Name = strings.TrimSpace(m.Name)
	m.Unit = strings.TrimSpace(m.Unit)
	m.Hint = strings.TrimSpace(m.Hint)
	if m.Kind == "" {
		m.Kind = KindNumeric
	}
	if m.ScaleDirection == "" {
		m.ScaleDirection = ScaleNeutral
	}
	if m.Kind == KindScale {
		m.Hint = ""
		if len(m.ScaleValues) > 0 {
			m.Step = 1
			m.Min = m.ScaleValues[0]
			m.Max = m.ScaleValues[len(m.ScaleValues)-1]
			// Scale measurements derive their bounds from the list, so the
			// generic validator still passes min < max once the list is valid.
			if m.Min >= m.Max {
				return errors.New("la liste doit couvrir au moins deux valeurs distinctes")
			}
		}
		// Targets outside the list make no sense.
		if m.TargetMin != nil && !containsScaleValue(m.ScaleValues, *m.TargetMin) {
			return errors.New("l’objectif minimum doit faire partie de la liste")
		}
		if m.TargetMax != nil && !containsScaleValue(m.ScaleValues, *m.TargetMax) {
			return errors.New("l’objectif maximum doit faire partie de la liste")
		}
	}
	if err := m.validateDefinition(); err != nil {
		return err
	}
	if err := validateCategoryRef(s.db, m.CategoryID); err != nil {
		return err
	}
	var encodedScale any
	if m.Kind == KindScale {
		encoded, err := encodeScaleValues(m.ScaleValues)
		if err != nil {
			return err
		}
		encodedScale = encoded
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if m.ID == 0 {
		key, err := uniqueMeasurementKey(tx, m.Name)
		if err != nil {
			return err
		}
		// The reminder column is left at its DEFAULT (0) since v0.4.0: the reminder is now global.
		nextArgs := []any{key, m.Name, m.Unit, m.Kind, encodedScale, m.ScaleDirection, m.Step, m.Min, m.Max,
			nullableFloat(m.TargetMin), nullableFloat(m.TargetMax), nullableFloat(m.DefaultValue), m.Hint, m.Archived,
			nullableID(m.CategoryID), m.Hidden}
		if _, err := tx.Exec(`
INSERT INTO measurements (key, name, unit, kind, scale_values, scale_direction, step, min_value, max_value,
  target_min, target_max, default_value, hint, position, archived_at, category_id, hidden)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
  (SELECT COALESCE(MAX(position), 0) + 1 FROM measurements),
  CASE WHEN ? THEN CURRENT_TIMESTAMP END, ?, ?)`,
			nextArgs...); err != nil {
			return err
		}
		return tx.Commit()
	}

	var existingKind string
	if err := tx.QueryRow("SELECT kind FROM measurements WHERE id = ?", m.ID).Scan(&existingKind); err != nil {
		return err
	}
	if existingKind != "" && existingKind != m.Kind {
		return errors.New("le type d’une mesure existante ne peut pas changer")
	}

	rows, err := tx.Query("SELECT value FROM measurement_values WHERE measurement_id = ?", m.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var value float64
		if err := rows.Scan(&value); err != nil {
			rows.Close()
			return err
		}
		if !m.ValidValue(value) {
			rows.Close()
			return errors.New("le type ou les bornes excluent des valeurs déjà enregistrées")
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	// The reminder column is not updated since v0.4.0: the reminder is now global. Existing values stay for rollback.
	result, err := tx.Exec(`
UPDATE measurements SET name = ?, unit = ?, scale_values = ?, scale_direction = ?, step = ?, min_value = ?, max_value = ?,
  target_min = ?, target_max = ?, default_value = ?, hint = ?,
  archived_at = CASE WHEN ? THEN COALESCE(archived_at, CURRENT_TIMESTAMP) END,
  category_id = ?, hidden = ?
WHERE id = ?`, m.Name, m.Unit, encodedScale, m.ScaleDirection, m.Step, m.Min, m.Max,
		nullableFloat(m.TargetMin), nullableFloat(m.TargetMax), nullableFloat(m.DefaultValue),
		m.Hint, m.Archived, nullableID(m.CategoryID), m.Hidden, m.ID)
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

// DeleteMeasurement removes a definition only while it has no recorded value
// and never on a system row.
func (s *Store) DeleteMeasurement(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM measurements WHERE id = ?", id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return sql.ErrNoRows
	}
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM measurement_values WHERE measurement_id = ?", id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return errors.New("cette mesure a des valeurs: archive-la plutôt")
	}
	if name, err := objectiveUser(tx, "measurement_id", id); err != nil {
		return err
	} else if name != "" {
		return fmt.Errorf("l’objectif «\u00a0%s\u00a0» suit cette mesure\u00a0: change sa source avant de supprimer", name)
	}
	result, err := tx.Exec("DELETE FROM measurements WHERE id = ?", id)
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

// PurgeMeasurement erases an archived measurement or scale together with all
// of its recorded values, in one transaction. It refuses while the row is not
// archived, and refuses when a habit still derives from it, so a silent
// change never breaks the Habitudes page.
func (s *Store) PurgeMeasurement(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var archivedAt sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM measurements WHERE id = ?", id).Scan(&archivedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sql.ErrNoRows
		}
		return err
	}
	if !archivedAt.Valid || archivedAt.String == "" {
		return errors.New("archive-la avant de la supprimer")
	}
	var linkedName sql.NullString
	if err := tx.QueryRow(
		"SELECT name FROM habits WHERE derived_measurement_id = ? ORDER BY position, id LIMIT 1",
		id).Scan(&linkedName); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if linkedName.Valid {
		return fmt.Errorf("l’habitude «\u00a0%s\u00a0» la coche\u00a0: délie-la avant de supprimer", linkedName.String)
	}
	if name, err := objectiveUser(tx, "measurement_id", id); err != nil {
		return err
	} else if name != "" {
		return fmt.Errorf("l’objectif «\u00a0%s\u00a0» suit cette mesure\u00a0: change sa source avant de supprimer", name)
	}
	if _, err := tx.Exec("DELETE FROM measurement_values WHERE measurement_id = ?", id); err != nil {
		return err
	}
	result, err := tx.Exec("DELETE FROM measurements WHERE id = ?", id)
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

// ReorderMeasurements accepts an ordered subset of measurement ids (the rows
// of Mesures, or of Échelles). Those rows swap among the positions they
// already hold; every other row, system ones included, stays where it is.
func (s *Store) ReorderMeasurements(ids []int64) error {
	if len(ids) == 0 {
		return errors.New("order is empty")
	}
	given := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if given[id] {
			return errors.New("order is invalid")
		}
		given[id] = true
	}
	rows, err := s.db.Query("SELECT id FROM measurements ORDER BY position, id")
	if err != nil {
		return err
	}
	defer rows.Close()
	full := make([]int64, 0, len(ids))
	next := 0
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if given[id] {
			id = ids[next]
			next++
		}
		full = append(full, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if next != len(ids) {
		return errors.New("order is invalid")
	}
	return s.reorder("measurements", full)
}

// MeasurementValues returns values of active user-editable measurements between
// two dates.
func (s *Store) MeasurementValues(from, until string) ([]MeasurementValue, error) {
	rows, err := s.db.Query(`
SELECT v.day_date, v.measurement_id, v.value
FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
WHERE m.archived_at IS NULL AND v.day_date BETWEEN ? AND ?
ORDER BY v.day_date`, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []MeasurementValue
	for rows.Next() {
		var value MeasurementValue
		if err := rows.Scan(&value.Date, &value.MeasurementID, &value.Value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

// MeasurementValuesAll returns values between two dates, archived
// measurements included. Use it on the Tendances
// page when the user asks to include archived measurements.
func (s *Store) MeasurementValuesAll(from, until string) ([]MeasurementValue, error) {
	rows, err := s.db.Query(`
SELECT v.day_date, v.measurement_id, v.value
FROM measurement_values v
WHERE v.day_date BETWEEN ? AND ?
ORDER BY v.day_date`, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []MeasurementValue
	for rows.Next() {
		var value MeasurementValue
		if err := rows.Scan(&value.Date, &value.MeasurementID, &value.Value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

// ArchivedMeasurementDates returns the archive date (YYYY-MM-DD, UTC) of the
// given measurement ids. Non-archived ids are absent from the result.
func (s *Store) ArchivedMeasurementDates(ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return map[int64]string{}, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.Query(
		`SELECT id, DATE(archived_at) FROM measurements WHERE archived_at IS NOT NULL AND id IN (`+placeholders+`)`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var date sql.NullString
		if err := rows.Scan(&id, &date); err != nil {
			return nil, err
		}
		if date.Valid {
			result[id] = date.String
		}
	}
	return result, rows.Err()
}

// MeasurementExportRows returns every recorded value, archived measurements
// included.
func (s *Store) MeasurementExportRows() ([]MeasurementExportRow, error) {
	rows, err := s.db.Query(`
SELECT v.day_date, m.key, m.name, m.unit, v.value
FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
ORDER BY v.day_date, m.position, m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []MeasurementExportRow
	for rows.Next() {
		var row MeasurementExportRow
		if err := rows.Scan(&row.Date, &row.Key, &row.Name, &row.Unit, &row.Value); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// MissingReminderMeasurements lists active measurements without a value on date.
// The per-measurement reminder opt-in column is frozen since v0.4.0: the reminder is now global.
func (s *Store) MissingReminderMeasurements(date string) ([]string, error) {
	rows, err := s.db.Query(`
SELECT m.name FROM measurements m
LEFT JOIN measurement_values v ON v.measurement_id = m.id AND v.day_date = ?
WHERE m.archived_at IS NULL AND v.value IS NULL
ORDER BY m.position, m.id`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (m Measurement) validateDefinition() error {
	switch {
	case m.Name == "" || len([]rune(m.Name)) > 80:
		return errors.New("nom de mesure requis (80 caractères max.)")
	case len([]rune(m.Unit)) > 20:
		return errors.New("unité trop longue (20 caractères max.)")
	case len([]rune(m.Hint)) > 200:
		return errors.New("aide trop longue (200 caractères max.)")
	}
	if m.Kind == KindScale {
		if m.ScaleDirection != ScaleNeutral && m.ScaleDirection != ScaleHigher && m.ScaleDirection != ScaleLower {
			return errors.New("sens de l’échelle invalide")
		}
		if len(m.ScaleValues) < minScalePoints {
			return fmt.Errorf("au moins %d valeurs requises", minScalePoints)
		}
		if len(m.ScaleValues) > maxScalePoints {
			return fmt.Errorf("au plus %d valeurs autorisées", maxScalePoints)
		}
		for i, v := range m.ScaleValues {
			if !finite(v) {
				return errors.New("les valeurs doivent être des nombres finis")
			}
			if i > 0 && v <= m.ScaleValues[i-1] {
				return errors.New("les valeurs doivent être strictement croissantes")
			}
		}
		if m.TargetMin != nil && !containsScaleValue(m.ScaleValues, *m.TargetMin) {
			return errors.New("l’objectif minimum doit faire partie de la liste")
		}
		if m.TargetMax != nil && !containsScaleValue(m.ScaleValues, *m.TargetMax) {
			return errors.New("l’objectif maximum doit faire partie de la liste")
		}
		if m.TargetMin != nil && m.TargetMax != nil && *m.TargetMin > *m.TargetMax {
			return errors.New("l’objectif minimum dépasse l’objectif maximum")
		}
		if m.DefaultValue != nil && !m.ValidValue(*m.DefaultValue) {
			return errors.New("la valeur par défaut doit faire partie de la liste")
		}
		return nil
	}
	switch {
	case !validStep(m.Step):
		return errors.New("précision invalide")
	case !finite(m.Min) || !finite(m.Max) || m.Min >= m.Max:
		return errors.New("le minimum doit être inférieur au maximum")
	case !alignedToStep(m.Min, m.Step) || !alignedToStep(m.Max, m.Step):
		return errors.New("les bornes doivent respecter la précision")
	}
	for _, target := range []*float64{m.TargetMin, m.TargetMax} {
		if target != nil && (!finite(*target) || *target < m.Min || *target > m.Max) {
			return errors.New("l’objectif doit être entre le minimum et le maximum")
		}
	}
	if m.TargetMin != nil && m.TargetMax != nil && *m.TargetMin > *m.TargetMax {
		return errors.New("l’objectif minimum dépasse l’objectif maximum")
	}
	if m.DefaultValue != nil && !m.ValidValue(*m.DefaultValue) {
		return errors.New("la valeur par défaut est hors bornes ou ne respecte pas la précision")
	}
	return nil
}

func (m Measurement) ValidValue(value float64) bool {
	if !finite(value) {
		return false
	}
	if m.Kind == KindScale {
		return containsScaleValue(m.ScaleValues, value)
	}
	const epsilon = 1e-9
	return value >= m.Min-epsilon && value <= m.Max+epsilon && alignedToStep(value, m.Step)
}

// containsScaleValue returns true when value equals one of the listed values,
// with tolerance for small float rounding.
func containsScaleValue(values []float64, value float64) bool {
	const epsilon = 1e-9
	for _, v := range values {
		if math.Abs(v-value) < epsilon {
			return true
		}
	}
	return false
}

// encodeScaleValues turns the list into a compact JSON array for storage.
func encodeScaleValues(values []float64) (string, error) {
	if len(values) == 0 {
		return "", errors.New("liste de valeurs vide")
	}
	buf, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("encode scale values: %w", err)
	}
	return string(buf), nil
}

// decodeScaleValues parses the JSON array stored in scale_values.
func decodeScaleValues(raw string) ([]float64, error) {
	var values []float64
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, fmt.Errorf("decode scale values: %w", err)
	}
	return values, nil
}

// parseScaleList parses the user-entered string, accepting commas, spaces and
// French decimals ("1, 2, 3, 5, 8, 13").
func parseScaleList(raw string) ([]float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	// Normalize separators: commas and whitespace both split; then any
	// French decimal comma inside an entry has already been converted by
	// the split-then-replace order (we split on "," and "\n" then replace
	// semicolons).
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\t' || r == ' '
	})
	if len(parts) == 0 {
		return nil, nil
	}
	values := make([]float64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.ReplaceAll(part, ",", "."))
		if part == "" {
			continue
		}
		v, err := strconv.ParseFloat(part, 64)
		if err != nil || !finite(v) {
			return nil, fmt.Errorf("valeur invalide: %q", part)
		}
		values = append(values, v)
	}
	return values, nil
}

// formatScaleList renders the scale values back as a comma-separated string.
func formatScaleList(values []float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = formatNumber(v)
	}
	return strings.Join(parts, ", ")
}

// expandScaleRange builds an explicit scale list from a min/step/max range.
// The range is inclusive; the last emitted value must equal max (small epsilon
// tolerance), otherwise the step does not divide the range cleanly.
func expandScaleRange(minValue, step, maxValue float64) ([]float64, error) {
	switch {
	case !finite(minValue) || !finite(step) || !finite(maxValue):
		return nil, errors.New("les bornes et le pas doivent être des nombres finis")
	case step <= 0:
		return nil, errors.New("le pas doit être supérieur à zéro")
	case minValue >= maxValue:
		return nil, errors.New("le minimum doit être inférieur au maximum")
	}
	span := maxValue - minValue
	steps := span / step
	rounded := math.Round(steps)
	if math.Abs(steps-rounded) > 1e-6 {
		return nil, errors.New("le pas ne divise pas la plage de manière égale")
	}
	count := int(rounded) + 1
	if count < minScalePoints {
		return nil, fmt.Errorf("au moins %d valeurs requises", minScalePoints)
	}
	if count > maxScalePoints {
		return nil, fmt.Errorf("au plus %d valeurs autorisées", maxScalePoints)
	}
	values := make([]float64, count)
	for i := 0; i < count; i++ {
		values[i] = math.Round((minValue+float64(i)*step)*1e6) / 1e6
	}
	return values, nil
}

// TargetState returns "missing", "goal", "outside", or "recorded" when no target is set.
func (m Measurement) TargetState(value *float64) string {
	switch {
	case value == nil:
		return "missing"
	case m.TargetMin == nil && m.TargetMax == nil:
		return "recorded"
	case (m.TargetMin == nil || *value >= *m.TargetMin-1e-9) && (m.TargetMax == nil || *value <= *m.TargetMax+1e-9):
		return "goal"
	default:
		return "outside"
	}
}

func (m Measurement) Integer() bool { return m.Step == 1 }

func validStep(step float64) bool {
	for _, allowed := range allowedSteps {
		if step == allowed {
			return true
		}
	}
	return false
}

func alignedToStep(value, step float64) bool {
	quotient := value / step
	return math.Abs(quotient-math.Round(quotient)) < 1e-6
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

// parseDecimal accepts "7.25" or "7,25"; empty means no value.
func parseDecimal(raw string) (*float64, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || !finite(value) {
		return nil, errors.New("nombre invalide")
	}
	return &value, nil
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(math.Round(value*1e6)/1e6, 'f', -1, 64)
}

func formatOptionalNumber(value *float64) string {
	if value == nil {
		return ""
	}
	return formatNumber(*value)
}

var keyReplacer = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u", "ú", "u",
	"ÿ", "y", "œ", "oe", "æ", "ae",
)

// measurementKey turns a name into a stable ASCII slug used by CSV and Grafana.
func measurementKey(name string) string {
	var builder strings.Builder
	dash := false
	for _, r := range keyReplacer.Replace(strings.ToLower(name)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			builder.WriteRune(r)
			dash = false
		} else if builder.Len() > 0 && !dash {
			builder.WriteByte('-')
			dash = true
		}
	}
	key := strings.TrimSuffix(builder.String(), "-")
	if len(key) > 40 {
		key = strings.TrimSuffix(key[:40], "-")
	}
	if key == "" {
		key = "mesure"
	}
	return key
}

func uniqueMeasurementKey(tx *sql.Tx, name string) (string, error) {
	base := measurementKey(name)
	for suffix := 1; ; suffix++ {
		key := base
		if suffix > 1 {
			key = base + "-" + strconv.Itoa(suffix)
		}
		var count int
		if err := tx.QueryRow("SELECT COUNT(*) FROM measurements WHERE key = ?", key).Scan(&count); err != nil {
			return "", err
		}
		if count == 0 {
			return key, nil
		}
	}
}
