package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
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
)

// systemMeasurementKeys lists measurement rows the user must not edit through
// /measurements or see as regular measurement cards. They back a built-in
// concept (the day rating) through the generic scale machinery.
var systemMeasurementKeys = map[string]bool{"note-journee": true}

// isSystemMeasurement is true for a measurement row that backs a built-in concept.
func isSystemMeasurement(key string) bool { return systemMeasurementKeys[key] }

// Measurement is a user-defined daily value. Numeric values must be a multiple of
// Step between Min and Max. Scale values must appear in ScaleValues verbatim.
type Measurement struct {
	ID          int64
	Key         string
	Name        string
	Unit        string
	Kind        string
	ScaleValues []float64
	Step        float64
	Min         float64
	Max         float64
	TargetMin   *float64
	TargetMax   *float64
	// DefaultValue is written to measurement_values on SaveDay when the posted
	// value is blank, and rendered as the HTML placeholder on the Journée
	// input. nil keeps the historical behavior (blank means unknown).
	DefaultValue *float64
	Hint         string
	Position     int
	Reminder     bool
	Archived     bool
	ValueCount   int
}

// IsScale reports whether the measurement is a scale measurement.
func (m Measurement) IsScale() bool { return m.Kind == KindScale }

// IsSystem reports whether this row backs a built-in concept (not user-editable).
func (m Measurement) IsSystem() bool { return isSystemMeasurement(m.Key) }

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
       COALESCE(m.scale_values, ''), m.step, m.min_value, m.max_value,
       m.target_min, m.target_max, m.default_value, m.hint, m.position, m.reminder, m.archived_at IS NOT NULL`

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
// coffee and rating. They mirror the "sommeil", "cafes" and "note-journee" values.
const legacyBackfill = `
INSERT OR IGNORE INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.sleep_minutes / 60.0 FROM days d JOIN measurements m ON m.key = 'sommeil'
WHERE d.sleep_minutes IS NOT NULL;
INSERT OR IGNORE INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.coffee_count FROM days d JOIN measurements m ON m.key = 'cafes'
WHERE d.coffee_count IS NOT NULL;
INSERT OR IGNORE INTO measurement_values (day_date, measurement_id, value)
SELECT d.date, m.id, d.rating FROM days d JOIN measurements m ON m.key = 'note-journee'
WHERE d.rating IS NOT NULL;`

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

// ratingMirror pulls the current note-journee value into days.rating for the
// given date. Kept as a separate statement so the rating-via-measurement path
// updates days.rating too (and v0.5.x rollback keeps seeing the rating).
const ratingMirror = `
UPDATE days SET rating = (
  SELECT CAST(v.value AS INTEGER)
  FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
  WHERE m.key = 'note-journee' AND v.day_date = days.date
    AND v.value IN (1, 2, 3, 5, 8, 13)
) WHERE date = ?`

func (s *Store) migrateMeasurements() error {
	if _, err := s.db.Exec(measurementSchema); err != nil {
		return fmt.Errorf("migrate measurements: %w", err)
	}
	// Additive migrations for v0.6.0: kind + scale_values. Older rows default
	// to numeric so v0.5.x data keeps validating.
	for _, migration := range []struct{ name, sql string }{
		{"kind", "ALTER TABLE measurements ADD COLUMN kind TEXT NOT NULL DEFAULT 'numeric' CHECK (kind IN ('numeric', 'scale'))"},
		{"scale_values", "ALTER TABLE measurements ADD COLUMN scale_values TEXT"},
		// v0.8.0: optional default value, saved on blank input and rendered
		// as the Journée placeholder. Older images ignore the column.
		{"default_value", "ALTER TABLE measurements ADD COLUMN default_value REAL"},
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
	// v0.6.0: seed the "note-journee" scale measurement that backs the day
	// rating. It is a system row, hidden from /measurements and from the
	// Journée / Tendances measurement loops.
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
INSERT OR IGNORE INTO measurements (key, name, unit, kind, scale_values, step, min_value, max_value, hint, position, reminder)
VALUES ('note-journee', 'Note de la journée', '', 'scale', ?, 1, 1, 13, '1 = très difficile · 13 = excellente',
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
	return tx.Commit()
}

type rowScanner interface{ Scan(...any) error }

func scanMeasurement(row rowScanner, extra ...any) (Measurement, error) {
	var m Measurement
	var targetMin, targetMax, defaultValue sql.NullFloat64
	var scaleValues string
	dest := append([]any{&m.ID, &m.Key, &m.Name, &m.Unit, &m.Kind, &scaleValues,
		&m.Step, &m.Min, &m.Max,
		&targetMin, &targetMax, &defaultValue, &m.Hint, &m.Position, &m.Reminder, &m.Archived}, extra...)
	if err := row.Scan(dest...); err != nil {
		return m, err
	}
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
	if scaleValues != "" {
		values, err := decodeScaleValues(scaleValues)
		if err != nil {
			return m, fmt.Errorf("mesure %s: %w", m.Key, err)
		}
		m.ScaleValues = values
	}
	return m, nil
}

// systemKeyPlaceholders returns a comma-separated list of ? placeholders and
// the matching args for exclusion queries.
func systemKeyPlaceholders() (string, []any) {
	keys := make([]string, 0, len(systemMeasurementKeys))
	for key := range systemMeasurementKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	placeholders := strings.TrimRight(strings.Repeat("?,", len(keys)), ",")
	args := make([]any, len(keys))
	for i, key := range keys {
		args[i] = key
	}
	return placeholders, args
}

// Measurements returns every user-editable definition, archived ones included,
// in display order. System rows (the day rating mirror) are hidden.
func (s *Store) Measurements() ([]Measurement, error) {
	return s.measurementsFiltered("")
}

// NumericMeasurements returns user-editable numeric definitions in display
// order. Scale rows and system rows are excluded.
func (s *Store) NumericMeasurements() ([]Measurement, error) {
	return s.measurementsFiltered(KindNumeric)
}

// LinkableMeasurements returns every user-editable measurement (numeric or
// scale) in display order. System rows are excluded. Callers still have to
// filter out archived rows and rows without a default_value before offering
// them as habit-link candidates.
func (s *Store) LinkableMeasurements() ([]Measurement, error) {
	return s.measurementsFiltered("")
}

// Scales returns user-editable scale definitions in display order. Numeric
// rows and system rows are excluded.
func (s *Store) Scales() ([]Measurement, error) {
	return s.measurementsFiltered(KindScale)
}

// SystemScales returns scale rows backed by Praxis itself (e.g. the
// `note-journee` mirror of the day rating). They are shown read-only on
// /scales so the user can see which built-in scales exist.
func (s *Store) SystemScales() ([]Measurement, error) {
	placeholders, args := systemKeyPlaceholders()
	rows, err := s.db.Query(`SELECT `+measurementColumns+`,
       (SELECT COUNT(*) FROM measurement_values v WHERE v.measurement_id = m.id)
FROM measurements m WHERE m.kind = 'scale' AND m.key IN (`+placeholders+`)
ORDER BY m.position, m.id`, args...)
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

func (s *Store) measurementsFiltered(kind string) ([]Measurement, error) {
	placeholders, args := systemKeyPlaceholders()
	query := `SELECT ` + measurementColumns + `,
       (SELECT COUNT(*) FROM measurement_values v WHERE v.measurement_id = m.id)
FROM measurements m WHERE m.key NOT IN (` + placeholders + `)`
	if kind != "" {
		query += ` AND m.kind = ?`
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
	placeholders, args := systemKeyPlaceholders()
	rows, err := s.db.Query(`SELECT `+measurementColumns+`
FROM measurements m WHERE m.archived_at IS NULL AND m.key NOT IN (`+placeholders+`)
ORDER BY m.position, m.id`, args...)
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

// MeasurementByKey returns a single measurement row by key, system rows included.
// Returns sql.ErrNoRows if the row does not exist.
func (s *Store) MeasurementByKey(key string) (Measurement, error) {
	return scanMeasurement(s.db.QueryRow(`SELECT `+measurementColumns+` FROM measurements m WHERE m.key = ?`, key))
}

// dayMeasurements lists active definitions plus archived ones holding a value
// on date, so editing an old day never hides recorded data. System rows (the
// day rating mirror) are excluded; the Journée page renders the rating
// through its dedicated fieldset.
func (s *Store) dayMeasurements(date string) ([]DayMeasurement, error) {
	placeholders, systemArgs := systemKeyPlaceholders()
	args := append([]any{date}, systemArgs...)
	rows, err := s.db.Query(`SELECT `+measurementColumns+`, v.value
FROM measurements m
LEFT JOIN measurement_values v ON v.measurement_id = m.id AND v.day_date = ?
WHERE m.key NOT IN (`+placeholders+`) AND (m.archived_at IS NULL OR v.value IS NOT NULL)
ORDER BY m.position, m.id`, args...)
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
	if _, err := tx.Exec(legacyMirror, date); err != nil {
		return err
	}
	_, err := tx.Exec(ratingMirror, date)
	return err
}

func (s *Store) SaveMeasurement(m Measurement) error {
	m.Name = strings.TrimSpace(m.Name)
	m.Unit = strings.TrimSpace(m.Unit)
	m.Hint = strings.TrimSpace(m.Hint)
	if m.Kind == "" {
		m.Kind = KindNumeric
	}
	if m.Kind == KindScale {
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
		// New user measurements inherit the next position from the user-visible set,
		// so adding one keeps positions contiguous even when system rows exist.
		placeholders, systemArgs := systemKeyPlaceholders()
		nextArgs := append([]any{key, m.Name, m.Unit, m.Kind, encodedScale, m.Step, m.Min, m.Max,
			nullableFloat(m.TargetMin), nullableFloat(m.TargetMax), nullableFloat(m.DefaultValue), m.Hint}, systemArgs...)
		nextArgs = append(nextArgs, m.Archived)
		if _, err := tx.Exec(`
INSERT INTO measurements (key, name, unit, kind, scale_values, step, min_value, max_value,
  target_min, target_max, default_value, hint, position, archived_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
  (SELECT COALESCE(MAX(position), 0) + 1 FROM measurements WHERE key NOT IN (`+placeholders+`)),
  CASE WHEN ? THEN CURRENT_TIMESTAMP END)`,
			nextArgs...); err != nil {
			return err
		}
		return tx.Commit()
	}

	// Editing a system row from the user UI is not allowed.
	var existingKey string
	var existingKind string
	if err := tx.QueryRow("SELECT key, kind FROM measurements WHERE id = ?", m.ID).Scan(&existingKey, &existingKind); err != nil {
		return err
	}
	if isSystemMeasurement(existingKey) {
		return errors.New("cette mesure est gérée par Praxis et n’est pas modifiable")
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
UPDATE measurements SET name = ?, unit = ?, scale_values = ?, step = ?, min_value = ?, max_value = ?,
  target_min = ?, target_max = ?, default_value = ?, hint = ?,
  archived_at = CASE WHEN ? THEN COALESCE(archived_at, CURRENT_TIMESTAMP) END
WHERE id = ?`, m.Name, m.Unit, encodedScale, m.Step, m.Min, m.Max,
		nullableFloat(m.TargetMin), nullableFloat(m.TargetMax), nullableFloat(m.DefaultValue),
		m.Hint, m.Archived, m.ID)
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
	var key string
	if err := tx.QueryRow("SELECT key FROM measurements WHERE id = ?", id).Scan(&key); err != nil {
		return err
	}
	if isSystemMeasurement(key) {
		return errors.New("cette mesure est gérée par Praxis et n’est pas supprimable")
	}
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM measurement_values WHERE measurement_id = ?", id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return errors.New("cette mesure a des valeurs: archive-la plutôt")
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
// two dates. System rows (the day rating mirror) are excluded.
func (s *Store) MeasurementValues(from, until string) ([]MeasurementValue, error) {
	placeholders, systemArgs := systemKeyPlaceholders()
	args := append(systemArgs, from, until)
	rows, err := s.db.Query(`
SELECT v.day_date, v.measurement_id, v.value
FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
WHERE m.archived_at IS NULL AND m.key NOT IN (`+placeholders+`) AND v.day_date BETWEEN ? AND ?
ORDER BY v.day_date`, args...)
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
// measurements included, system rows excluded. Use it on the Tendances
// page when the user asks to include archived measurements.
func (s *Store) MeasurementValuesAll(from, until string) ([]MeasurementValue, error) {
	placeholders, systemArgs := systemKeyPlaceholders()
	args := append(systemArgs, from, until)
	rows, err := s.db.Query(`
SELECT v.day_date, v.measurement_id, v.value
FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
WHERE m.key NOT IN (`+placeholders+`) AND v.day_date BETWEEN ? AND ?
ORDER BY v.day_date`, args...)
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
// included, system rows excluded (the day rating is exported through the
// dedicated rating CSV column).
func (s *Store) MeasurementExportRows() ([]MeasurementExportRow, error) {
	placeholders, systemArgs := systemKeyPlaceholders()
	rows, err := s.db.Query(`
SELECT v.day_date, m.key, m.name, m.unit, v.value
FROM measurement_values v JOIN measurements m ON m.id = v.measurement_id
WHERE m.key NOT IN (`+placeholders+`)
ORDER BY v.day_date, m.position, m.id`, systemArgs...)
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
	placeholders, systemArgs := systemKeyPlaceholders()
	args := append([]any{date}, systemArgs...)
	rows, err := s.db.Query(`
SELECT m.name FROM measurements m
LEFT JOIN measurement_values v ON v.measurement_id = m.id AND v.day_date = ?
WHERE m.archived_at IS NULL AND m.key NOT IN (`+placeholders+`) AND v.value IS NULL
ORDER BY m.position, m.id`, args...)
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
