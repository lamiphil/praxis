package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Objectives sit above habits and measurements. Each one reads its progress
// from an existing source (a habit for count, a measurement or scale for
// threshold and trend) or is ticked by hand (milestone). Recurring objectives
// are judged per day, week, month or year; the others run to a deadline.
//
// Closed periods are frozen in objective_periods once their data entry window
// has passed, together with the name, importance and target in force. Later
// edits only change open and future periods, and recaps read the frozen rows.
const objectiveSchema = `
CREATE TABLE IF NOT EXISTS objectives (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    evaluator TEXT NOT NULL CHECK (evaluator IN ('milestone', 'count', 'threshold', 'trend')),
    habit_id INTEGER REFERENCES habits(id),
    measurement_id INTEGER REFERENCES measurements(id),
    cadence TEXT NOT NULL CHECK (cadence IN ('day', 'week', 'month', 'year', 'deadline')),
    target REAL,
    comparator TEXT NOT NULL DEFAULT '>=' CHECK (comparator IN ('>=', '<=')),
    baseline REAL,
    start_date TEXT NOT NULL,
    deadline TEXT,
    importance TEXT NOT NULL DEFAULT 'normal' CHECK (importance IN ('low', 'normal', 'high')),
    category_id INTEGER REFERENCES categories(id),
    achieved_on TEXT,
    archived_at TEXT,
    position INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS objective_periods (
    objective_id INTEGER NOT NULL REFERENCES objectives(id) ON DELETE CASCADE,
    period_start TEXT NOT NULL,
    period_end TEXT NOT NULL,
    name TEXT NOT NULL,
    importance TEXT NOT NULL,
    target REAL,
    actual REAL,
    score INTEGER NOT NULL,
    met INTEGER NOT NULL CHECK (met IN (0, 1)),
    frozen_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (objective_id, period_start)
);
CREATE TABLE IF NOT EXISTS recap_reflections (
    cadence TEXT NOT NULL,
    period_start TEXT NOT NULL,
    worked TEXT NOT NULL DEFAULT '',
    blocked TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    choices TEXT NOT NULL DEFAULT '{}',
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (cadence, period_start)
);`

const (
	EvalMilestone = "milestone"
	EvalCount     = "count"
	EvalThreshold = "threshold"
	EvalTrend     = "trend"

	CadenceYear     = "year"
	CadenceDeadline = "deadline"

	StatusAchieved = "achieved"
	StatusAhead    = "ahead"
	StatusOnTrack  = "on_track"
	StatusAtRisk   = "at_risk"
	StatusPending  = "pending"
	StatusMissed   = "missed"
	StatusArchived = "archived"
)

// freezeLag is how many days after a period ends its result is frozen, so a
// day filled in late still counts.
const freezeLag = 2

var importanceWeight = map[string]float64{"low": 0.5, "normal": 1, "high": 2}

type Objective struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Evaluator     string   `json:"evaluator"`
	HabitID       *int64   `json:"habitId"`
	MeasurementID *int64   `json:"measurementId"`
	Cadence       string   `json:"cadence"`
	Target        *float64 `json:"target"`
	Comparator    string   `json:"comparator"`
	Baseline      *float64 `json:"baseline"`
	StartDate     string   `json:"startDate"`
	Deadline      string   `json:"deadline"`
	Importance    string   `json:"importance"`
	CategoryID    *int64   `json:"categoryId"`
	AchievedOn    string   `json:"achievedOn"`
	Archived      bool     `json:"archived"`
	Position      int      `json:"position"`
}

func (o Objective) recurring() bool { return o.Cadence != CadenceDeadline }

const objectiveColumns = `id, name, evaluator, habit_id, measurement_id, cadence, target, comparator, baseline,
start_date, COALESCE(deadline, ''), importance, category_id, COALESCE(achieved_on, ''), archived_at IS NOT NULL, position`

func scanObjective(row rowScanner) (Objective, error) {
	var o Objective
	var habit, measurement, category sql.NullInt64
	var target, baseline sql.NullFloat64
	if err := row.Scan(&o.ID, &o.Name, &o.Evaluator, &habit, &measurement, &o.Cadence, &target, &o.Comparator,
		&baseline, &o.StartDate, &o.Deadline, &o.Importance, &category, &o.AchievedOn, &o.Archived, &o.Position); err != nil {
		return o, err
	}
	o.HabitID, o.MeasurementID, o.CategoryID = scanNullableID(habit), scanNullableID(measurement), scanNullableID(category)
	o.Target, o.Baseline = nullFloat(target), nullFloat(baseline)
	return o, nil
}

func nullFloat(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}

func (s *Store) Objectives() ([]Objective, error) {
	rows, err := s.db.Query(`SELECT ` + objectiveColumns + ` FROM objectives ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Objective
	for rows.Next() {
		o, err := scanObjective(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) objective(id int64) (Objective, error) {
	return scanObjective(s.db.QueryRow(`SELECT `+objectiveColumns+` FROM objectives WHERE id = ?`, id))
}

// maxPerPeriod is the most a count objective can reach in one period: one
// tick a day.
func maxPerPeriod(cadence string) float64 {
	switch cadence {
	case PeriodDay:
		return 1
	case PeriodWeek:
		return 7
	case PeriodMonth:
		return 31
	case CadenceYear:
		return 366
	}
	return math.Inf(1)
}

func validCadence(c string) bool {
	return validPeriod(c) || c == CadenceYear || c == CadenceDeadline
}

func (s *Store) normalizeObjective(o *Objective) error {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" || utf8.RuneCountInString(o.Name) > 80 {
		return errors.New("donne un nom à l’objectif (80 caractères max)")
	}
	if o.Importance == "" {
		o.Importance = "normal"
	}
	if _, ok := importanceWeight[o.Importance]; !ok {
		return errors.New("importance invalide")
	}
	if o.Comparator == "" {
		o.Comparator = ">="
	}
	if o.Comparator != ">=" && o.Comparator != "<=" {
		return errors.New("comparaison invalide")
	}
	if !validISODate(o.StartDate) {
		return errors.New("date de début invalide")
	}
	if o.Deadline != "" && (!validISODate(o.Deadline) || o.Deadline < o.StartDate) {
		return errors.New("l’échéance doit suivre la date de début")
	}
	switch o.Evaluator {
	case EvalMilestone:
		o.Cadence = CadenceDeadline
		o.HabitID, o.MeasurementID, o.Target, o.Baseline = nil, nil, nil, nil
	case EvalCount:
		if o.HabitID == nil {
			return errors.New("choisis l’habitude à compter")
		}
		o.MeasurementID, o.Baseline = nil, nil
		if o.Cadence == PeriodDay {
			one := 1.0
			o.Target = &one
		}
		if o.Target == nil || *o.Target < 1 || *o.Target != math.Trunc(*o.Target) {
			return errors.New("nombre de fois invalide")
		}
		if *o.Target > maxPerPeriod(o.Cadence) {
			return errors.New("ce nombre de fois dépasse la période")
		}
	case EvalThreshold:
		if o.MeasurementID == nil {
			return errors.New("choisis la mesure à suivre")
		}
		if o.Target == nil {
			return errors.New("indique le seuil")
		}
		o.HabitID, o.Baseline = nil, nil
	case EvalTrend:
		if o.MeasurementID == nil {
			return errors.New("choisis la mesure à suivre")
		}
		o.HabitID = nil
		o.Cadence = CadenceDeadline
		if o.Baseline == nil || o.Target == nil {
			return errors.New("indique le point de départ et la cible")
		}
		if *o.Baseline == *o.Target {
			return errors.New("la cible doit différer du point de départ")
		}
	default:
		return errors.New("type d’objectif invalide")
	}
	if !validCadence(o.Cadence) {
		return errors.New("rythme invalide")
	}
	if o.Cadence == CadenceDeadline && o.Evaluator != EvalMilestone && o.Deadline == "" {
		return errors.New("indique l’échéance")
	}
	if o.recurring() {
		o.Deadline = ""
	}
	var one int
	if o.HabitID != nil {
		if err := s.db.QueryRow("SELECT 1 FROM habits WHERE id = ?", *o.HabitID).Scan(&one); err != nil {
			return errors.New("habitude inconnue")
		}
	}
	if o.MeasurementID != nil {
		if err := s.db.QueryRow("SELECT 1 FROM measurements WHERE id = ?", *o.MeasurementID).Scan(&one); err != nil {
			return errors.New("mesure inconnue")
		}
	}
	return validateCategoryRef(s.db, o.CategoryID)
}

// SaveObjective creates (ID 0) or updates an objective and returns its id.
// The type and rhythm are fixed once a period is frozen: they define what the
// frozen rows mean.
func (s *Store) SaveObjective(o Objective) (int64, error) {
	if err := s.normalizeObjective(&o); err != nil {
		return 0, err
	}
	deadline := any(nil)
	if o.Deadline != "" {
		deadline = o.Deadline
	}
	args := []any{o.Name, o.Evaluator, nullableID(o.HabitID), nullableID(o.MeasurementID), o.Cadence,
		nullableFloat(o.Target), o.Comparator, nullableFloat(o.Baseline), o.StartDate, deadline, o.Importance, nullableID(o.CategoryID)}
	if o.ID == 0 {
		result, err := s.db.Exec(`INSERT INTO objectives
(name, evaluator, habit_id, measurement_id, cadence, target, comparator, baseline, start_date, deadline, importance, category_id, position)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM objectives))`, args...)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
	current, err := s.objective(o.ID)
	if err != nil {
		return 0, err
	}
	if current.Evaluator != o.Evaluator || current.Cadence != o.Cadence {
		var frozen int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM objective_periods WHERE objective_id = ?", o.ID).Scan(&frozen); err != nil {
			return 0, err
		}
		if frozen > 0 {
			return 0, errors.New("le type et le rythme sont figés par l’historique : crée un nouvel objectif")
		}
	}
	if _, err := s.db.Exec(`UPDATE objectives SET name = ?, evaluator = ?, habit_id = ?, measurement_id = ?, cadence = ?,
target = ?, comparator = ?, baseline = ?, start_date = ?, deadline = ?, importance = ?, category_id = ? WHERE id = ?`,
		append(args, o.ID)...); err != nil {
		return 0, err
	}
	return o.ID, nil
}

func (s *Store) ArchiveObjective(id int64, archived bool) error {
	return expectOne(s.db.Exec(`UPDATE objectives SET archived_at = CASE WHEN ? THEN CURRENT_TIMESTAMP ELSE NULL END WHERE id = ?`, archived, id))
}

// DeleteObjective erases an objective and its frozen history.
func (s *Store) DeleteObjective(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM objective_periods WHERE objective_id = ?", id); err != nil {
		return err
	}
	if err := expectOne(tx.Exec("DELETE FROM objectives WHERE id = ?", id)); err != nil {
		return err
	}
	return tx.Commit()
}

// SetMilestone marks a milestone reached on date, or clears it when date is
// empty. Clearing also drops its frozen row: it was a mistaken tick.
func (s *Store) SetMilestone(id int64, date string) error {
	o, err := s.objective(id)
	if err != nil {
		return err
	}
	if o.Evaluator != EvalMilestone {
		return errors.New("seul un jalon se coche à la main")
	}
	if date == "" {
		if _, err := s.db.Exec("DELETE FROM objective_periods WHERE objective_id = ?", id); err != nil {
			return err
		}
		return expectOne(s.db.Exec("UPDATE objectives SET achieved_on = NULL WHERE id = ?", id))
	}
	return expectOne(s.db.Exec("UPDATE objectives SET achieved_on = ? WHERE id = ?", date, id))
}

func expectOne(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// objectiveUsers names the first objective reading a habit or measurement,
// so deleting the source can be refused with a clear message.
func objectiveUser(q interface {
	QueryRow(string, ...any) *sql.Row
}, column string, id int64) (string, error) {
	var name string
	err := q.QueryRow("SELECT name FROM objectives WHERE "+column+" = ? ORDER BY position, id LIMIT 1", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// ---------- Evaluation ----------

type datedValue struct {
	date  string
	value float64
}

type objectiveData struct {
	done   map[string]bool
	values []datedValue
}

func (s *Store) objectiveData(o Objective) (objectiveData, error) {
	d := objectiveData{done: map[string]bool{}}
	switch {
	case o.HabitID != nil:
		rows, err := s.db.Query("SELECT day_date FROM habit_values WHERE habit_id = ? AND done = 1", *o.HabitID)
		if err != nil {
			return d, err
		}
		defer rows.Close()
		for rows.Next() {
			var date string
			if err := rows.Scan(&date); err != nil {
				return d, err
			}
			d.done[date] = true
		}
		return d, rows.Err()
	case o.MeasurementID != nil:
		rows, err := s.db.Query("SELECT day_date, value FROM measurement_values WHERE measurement_id = ? ORDER BY day_date", *o.MeasurementID)
		if err != nil {
			return d, err
		}
		defer rows.Close()
		for rows.Next() {
			var v datedValue
			if err := rows.Scan(&v.date, &v.value); err != nil {
				return d, err
			}
			d.values = append(d.values, v)
		}
		return d, rows.Err()
	}
	return d, nil
}

// ObjectivePeriod is one judged period. Score is 0–100.
type ObjectivePeriod struct {
	Start      string   `json:"start"`
	End        string   `json:"end"`
	Name       string   `json:"name"`
	Importance string   `json:"importance"`
	Target     *float64 `json:"target"`
	Actual     *float64 `json:"actual"`
	Score      int      `json:"score"`
	Met        bool     `json:"met"`
	Frozen     bool     `json:"frozen"`
}

func percent(value, of float64) int {
	if of <= 0 {
		if value >= of {
			return 100
		}
		return 0
	}
	return clampScore(int(math.Round(value / of * 100)))
}

func clampScore(v int) int { return max(0, min(100, v)) }

// evaluatePeriod judges o on [start, end], ignoring days after today.
func evaluatePeriod(o Objective, d objectiveData, start, end, today string) ObjectivePeriod {
	p := ObjectivePeriod{Start: start, End: end, Name: o.Name, Importance: o.Importance, Target: o.Target}
	last := min(end, today)
	target := 0.0
	if o.Target != nil {
		target = *o.Target
	}
	var inRange []float64
	for _, v := range d.values {
		if v.date >= start && v.date <= last {
			inRange = append(inRange, v.value)
		}
	}
	switch o.Evaluator {
	case EvalCount:
		n := 0
		for date := range d.done {
			if date >= start && date <= last {
				n++
			}
		}
		actual := float64(n)
		p.Actual, p.Met, p.Score = &actual, actual >= target, percent(actual, target)
	case EvalThreshold:
		if len(inRange) == 0 {
			return p
		}
		avg := mean(inRange)
		p.Actual = &avg
		if o.Comparator == "<=" {
			p.Met = avg <= target+1e-9
			switch {
			case p.Met:
				p.Score = 100
			case avg > 0:
				p.Score = percent(target, avg)
			}
		} else {
			p.Met = avg >= target-1e-9
			p.Score = percent(avg, target)
		}
	case EvalTrend:
		if len(inRange) == 0 || o.Baseline == nil {
			return p
		}
		// The recent level is the mean of the last seven recorded values.
		recent := inRange[max(0, len(inRange)-7):]
		avg := mean(recent)
		p.Actual = &avg
		p.Score = clampScore(int(math.Round((avg - *o.Baseline) / (target - *o.Baseline) * 100)))
		p.Met = p.Score >= 100
	}
	return p
}

func mean(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total / float64(len(values))
}

// objectivePeriod returns the calendar period of cadence holding date.
func objectivePeriod(date, cadence string) (string, string) {
	if cadence == CadenceYear && len(date) >= 4 {
		return date[:4] + "-01-01", date[:4] + "-12-31"
	}
	return periodBounds(date, cadence)
}

func daysBetween(from, to string) int {
	a, errA := time.Parse("2006-01-02", from)
	b, errB := time.Parse("2006-01-02", to)
	if errA != nil || errB != nil {
		return 0
	}
	return int(math.Round(b.Sub(a).Hours() / 24))
}

// elapsedShare is the share (0–100) of [start, end] already lived by today.
func elapsedShare(start, end, today string) int {
	total := daysBetween(start, end) + 1
	if total <= 0 {
		return 100
	}
	return clampScore((daysBetween(start, today) + 1) * 100 / total)
}

// paceStatus compares progress with the time already used. Projected at the
// current pace, an objective "on track" reaches its target by the end.
func paceStatus(score, expected int) string {
	switch {
	case score >= 100:
		return StatusAchieved
	case score >= expected+10:
		return StatusAhead
	case score >= expected-15:
		return StatusOnTrack
	}
	return StatusAtRisk
}

// ---------- Report ----------

type ObjectiveView struct {
	Objective
	SourceName string            `json:"sourceName"`
	SourceUnit string            `json:"sourceUnit"`
	Current    *ObjectivePeriod  `json:"current"`
	Progress   int               `json:"progress"`
	Expected   int               `json:"expected"`
	Status     string            `json:"status"`
	Hits       int               `json:"hits"`
	Judged     int               `json:"judged"`
	Discipline int               `json:"discipline"`
	Streak     int               `json:"streak"`
	History    []ObjectivePeriod `json:"history"`
	periods    []ObjectivePeriod // closed periods, oldest first
}

type CategoryScore struct {
	CategoryID int64 `json:"categoryId"`
	Progress   int   `json:"progress"`
	Discipline int   `json:"discipline"`
}

type RecapItem struct {
	ObjectiveID int64  `json:"objectiveId"`
	Name        string `json:"name"`
	Importance  string `json:"importance"`
	CategoryID  *int64 `json:"categoryId"`
	Cadence     string `json:"cadence"`
	Score       int    `json:"score"`
	Hits        int    `json:"hits"`
	Judged      int    `json:"judged"`
	Met         bool   `json:"met"`
	Delta       *int   `json:"delta"`
	Streak      int    `json:"streak"`
}

type RecapFact struct {
	Kind    string `json:"kind"` // streak or best
	Name    string `json:"name"`
	Value   int    `json:"value"`
	Cadence string `json:"cadence"`
}

type Reflection struct {
	Worked  string            `json:"worked"`
	Blocked string            `json:"blocked"`
	Note    string            `json:"note"`
	Choices map[string]string `json:"choices"`
	Saved   bool              `json:"saved"`
}

type Recap struct {
	Cadence    string      `json:"cadence"`
	Start      string      `json:"start"`
	End        string      `json:"end"`
	Final      bool        `json:"final"`
	Score      int         `json:"score"`
	Met        int         `json:"met"`
	Total      int         `json:"total"`
	Items      []RecapItem `json:"items"`
	Wins       []RecapItem `json:"wins"`
	Improved   []RecapItem `json:"improved"`
	Watch      []RecapItem `json:"watch"`
	Signature  *RecapFact  `json:"signature"`
	Reflection Reflection  `json:"reflection"`
}

type ObjectiveReport struct {
	Today      string          `json:"today"`
	Window     int             `json:"window"`
	Progress   int             `json:"progress"`
	Discipline int             `json:"discipline"`
	Categories []CategoryScore `json:"categories"`
	Objectives []ObjectiveView `json:"objectives"`
	Recaps     []Recap         `json:"recaps"`
}

func (s *Store) frozenPeriods() (map[int64]map[string]ObjectivePeriod, error) {
	rows, err := s.db.Query(`SELECT objective_id, period_start, period_end, name, importance, target, actual, score, met FROM objective_periods`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[string]ObjectivePeriod{}
	for rows.Next() {
		var id int64
		var p ObjectivePeriod
		var target, actual sql.NullFloat64
		if err := rows.Scan(&id, &p.Start, &p.End, &p.Name, &p.Importance, &target, &actual, &p.Score, &p.Met); err != nil {
			return nil, err
		}
		p.Target, p.Actual, p.Frozen = nullFloat(target), nullFloat(actual), true
		if out[id] == nil {
			out[id] = map[string]ObjectivePeriod{}
		}
		out[id][p.Start] = p
	}
	return out, rows.Err()
}

func (s *Store) freezePeriod(id int64, p ObjectivePeriod) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO objective_periods
(objective_id, period_start, period_end, name, importance, target, actual, score, met) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, p.Start, p.End, p.Name, p.Importance, nullableFloat(p.Target), nullableFloat(p.Actual), p.Score, p.Met)
	return err
}

type sourceName struct{ name, unit string }

func (s *Store) objectiveSourceNames() (map[int64]sourceName, map[int64]sourceName, error) {
	habits, measurements := map[int64]sourceName{}, map[int64]sourceName{}
	for _, q := range []struct {
		sql string
		out map[int64]sourceName
	}{{"SELECT id, name, '' FROM habits", habits}, {"SELECT id, name, unit FROM measurements", measurements}} {
		rows, err := s.db.Query(q.sql)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var id int64
			var n sourceName
			if err := rows.Scan(&id, &n.name, &n.unit); err != nil {
				rows.Close()
				return nil, nil, err
			}
			q.out[id] = n
		}
		rows.Close()
	}
	return habits, measurements, nil
}

// ObjectiveReport evaluates every objective as of today, freezes periods
// whose entry window has closed, and builds the scores and ready recaps.
// window is the Discipline look-back in days.
func (s *Store) ObjectiveReport(today string, window int) (ObjectiveReport, error) {
	report := ObjectiveReport{Today: today, Window: window, Progress: -1, Discipline: -1,
		Categories: []CategoryScore{}, Objectives: []ObjectiveView{}, Recaps: []Recap{}}
	objectives, err := s.Objectives()
	if err != nil {
		return report, err
	}
	frozen, err := s.frozenPeriods()
	if err != nil {
		return report, err
	}
	habitNames, measurementNames, err := s.objectiveSourceNames()
	if err != nil {
		return report, err
	}
	freezeUntil := addDays(today, -freezeLag)
	windowStart := addDays(today, -(window - 1))

	for _, o := range objectives {
		v := ObjectiveView{Objective: o, Progress: -1, Expected: -1, Discipline: -1, History: []ObjectivePeriod{}}
		if o.HabitID != nil {
			v.SourceName = habitNames[*o.HabitID].name
		}
		if o.MeasurementID != nil {
			v.SourceName, v.SourceUnit = measurementNames[*o.MeasurementID].name, measurementNames[*o.MeasurementID].unit
		}
		snaps := frozen[o.ID]
		if o.Archived {
			v.Status = StatusArchived
			for _, p := range snaps {
				v.periods = append(v.periods, p)
			}
			sort.Slice(v.periods, func(i, j int) bool { return v.periods[i].Start < v.periods[j].Start })
		} else if err := s.evaluateObjective(&v, snaps, today, freezeUntil, windowStart); err != nil {
			return report, err
		}
		for i := len(v.periods) - 1; i >= 0 && len(v.History) < 12; i-- {
			v.History = append(v.History, v.periods[i])
		}
		report.Objectives = append(report.Objectives, v)
	}

	type acc struct{ pw, pv, dw, dv float64 }
	total, byCategory := acc{}, map[int64]*acc{}
	var categoryOrder []int64
	for _, v := range report.Objectives {
		if v.Archived {
			continue
		}
		w := importanceWeight[v.Importance]
		targets := []*acc{&total}
		if v.CategoryID != nil {
			if byCategory[*v.CategoryID] == nil {
				byCategory[*v.CategoryID] = &acc{}
				categoryOrder = append(categoryOrder, *v.CategoryID)
			}
			targets = append(targets, byCategory[*v.CategoryID])
		}
		for _, a := range targets {
			if v.Progress >= 0 {
				a.pw, a.pv = a.pw+w, a.pv+w*float64(v.Progress)
			}
			if v.Discipline >= 0 {
				a.dw, a.dv = a.dw+w, a.dv+w*float64(v.Discipline)
			}
		}
	}
	ratio := func(weight, value float64) int {
		if weight == 0 {
			return -1
		}
		return int(math.Round(value / weight))
	}
	report.Progress, report.Discipline = ratio(total.pw, total.pv), ratio(total.dw, total.dv)
	for _, id := range categoryOrder {
		a := byCategory[id]
		report.Categories = append(report.Categories, CategoryScore{CategoryID: id, Progress: ratio(a.pw, a.pv), Discipline: ratio(a.dw, a.dv)})
	}

	report.Recaps, err = s.buildRecaps(report.Objectives, today)
	return report, err
}

func (s *Store) evaluateObjective(v *ObjectiveView, snaps map[string]ObjectivePeriod, today, freezeUntil, windowStart string) error {
	o := v.Objective
	d, err := s.objectiveData(o)
	if err != nil {
		return err
	}
	closed := func(start, end string) (ObjectivePeriod, error) {
		if p, ok := snaps[start]; ok {
			return p, nil
		}
		p := evaluatePeriod(o, d, start, end, today)
		if end <= freezeUntil {
			if err := s.freezePeriod(o.ID, p); err != nil {
				return p, err
			}
			p.Frozen = true
		}
		return p, nil
	}

	switch {
	case o.Evaluator == EvalMilestone:
		switch {
		case o.AchievedOn != "":
			p, ok := snaps[o.StartDate]
			if !ok {
				p = ObjectivePeriod{Start: o.StartDate, End: o.AchievedOn, Name: o.Name, Importance: o.Importance, Score: 100, Met: true}
				if err := s.freezePeriod(o.ID, p); err != nil {
					return err
				}
				p.Frozen = true
			}
			v.periods, v.Current, v.Status, v.Progress = []ObjectivePeriod{p}, &p, StatusAchieved, 100
		case o.Deadline != "" && today > o.Deadline:
			v.Status, v.Progress = StatusMissed, 0
		default:
			v.Status = StatusPending
			if o.Deadline != "" && o.StartDate <= today {
				v.Expected = elapsedShare(o.StartDate, o.Deadline, today)
			}
		}
		return nil

	case o.Cadence == CadenceDeadline:
		switch {
		case o.StartDate > today:
			v.Status = StatusPending
		case today > o.Deadline:
			p, err := closed(o.StartDate, o.Deadline)
			if err != nil {
				return err
			}
			v.periods, v.Current, v.Progress = []ObjectivePeriod{p}, &p, p.Score
			v.Status = StatusMissed
			if p.Met {
				v.Status = StatusAchieved
			}
		default:
			cur := evaluatePeriod(o, d, o.StartDate, o.Deadline, today)
			v.Current, v.Expected = &cur, elapsedShare(o.StartDate, o.Deadline, today)
			if o.Evaluator == EvalThreshold {
				v.Status, v.Progress = thresholdStatus(cur)
			} else if cur.Actual == nil {
				v.Status = StatusPending
			} else {
				v.Progress, v.Status = cur.Score, paceStatus(cur.Score, v.Expected)
			}
		}
		return nil
	}

	curStart, curEnd := objectivePeriod(today, o.Cadence)
	start, end := objectivePeriod(o.StartDate, o.Cadence)
	for end < curStart {
		p, err := closed(start, end)
		if err != nil {
			return err
		}
		v.periods = append(v.periods, p)
		start, end = objectivePeriod(addDays(end, 1), o.Cadence)
	}
	if o.StartDate > today {
		v.Status = StatusPending
	} else {
		cur := evaluatePeriod(o, d, curStart, curEnd, today)
		v.Current, v.Expected = &cur, elapsedShare(curStart, curEnd, today)
		switch {
		case o.Evaluator == EvalThreshold:
			v.Status, v.Progress = thresholdStatus(cur)
		case cur.Met:
			v.Status, v.Progress = StatusAchieved, 100
		case o.Cadence == PeriodDay:
			v.Status = StatusPending
		default:
			// Progress is judged against the pace the period asks for so far.
			v.Status = paceStatus(cur.Score, v.Expected)
			v.Progress = clampScore(cur.Score * 100 / max(v.Expected, 1))
		}
	}
	for _, p := range v.periods {
		if p.End >= windowStart {
			v.Judged++
			if p.Met {
				v.Hits++
			}
		}
	}
	// The ongoing period counts once reached and never breaks a streak.
	if v.Current != nil && v.Current.Met {
		v.Judged++
		v.Hits++
		v.Streak = 1
	}
	if v.Judged > 0 {
		v.Discipline = int(math.Round(float64(100*v.Hits) / float64(v.Judged)))
	}
	for i := len(v.periods) - 1; i >= 0 && v.periods[i].Met; i-- {
		v.Streak++
	}
	return nil
}

func thresholdStatus(p ObjectivePeriod) (string, int) {
	switch {
	case p.Actual == nil:
		return StatusPending, -1
	case p.Met:
		return StatusOnTrack, 100
	}
	return StatusAtRisk, p.Score
}

// ---------- Recaps ----------

// recapRange returns the last closed period of cadence before today.
func recapRange(cadence, today string) (string, string) {
	if cadence == PeriodDay {
		day := addDays(today, -1)
		return day, day
	}
	start, _ := objectivePeriod(today, cadence)
	return objectivePeriod(addDays(start, -1), cadence)
}

func cadenceRank(c string) int {
	switch c {
	case PeriodDay:
		return 0
	case PeriodWeek:
		return 1
	case PeriodMonth:
		return 2
	case CadenceYear:
		return 3
	}
	return 4
}

func (s *Store) buildRecaps(views []ObjectiveView, today string) ([]Recap, error) {
	recaps := []Recap{}
	for _, cadence := range []string{PeriodDay, PeriodWeek, PeriodMonth, CadenceYear} {
		start, end := recapRange(cadence, today)
		recap := recapFor(views, cadence, start, end)
		if recap.Total == 0 {
			continue
		}
		prevStart, prevEnd := recapRange(cadence, start)
		previous := map[int64]int{}
		for _, item := range recapFor(views, cadence, prevStart, prevEnd).Items {
			previous[item.ObjectiveID] = item.Score
		}
		for i := range recap.Items {
			if before, ok := previous[recap.Items[i].ObjectiveID]; ok {
				delta := recap.Items[i].Score - before
				recap.Items[i].Delta = &delta
			}
		}
		recap.Final = end <= addDays(today, -freezeLag)
		rankItems(&recap)
		reflection, err := s.Reflection(cadence, start)
		if err != nil {
			return nil, err
		}
		recap.Reflection = reflection
		recaps = append(recaps, recap)
	}
	return recaps, nil
}

// recapFor gathers every closed period ending inside [start, end] whose
// rhythm is at most the recap's, one item per objective.
func recapFor(views []ObjectiveView, cadence, start, end string) Recap {
	recap := Recap{Cadence: cadence, Start: start, End: end, Items: []RecapItem{}, Score: -1}
	var weight, weighted float64
	for _, v := range views {
		if cadenceRank(v.Cadence) > cadenceRank(cadence) && v.Cadence != CadenceDeadline {
			continue
		}
		item := RecapItem{ObjectiveID: v.ID, CategoryID: v.CategoryID, Cadence: v.Cadence}
		total, streak := 0, 0
		for _, p := range v.periods {
			if p.End > end {
				break
			}
			if p.Met {
				streak++
			} else {
				streak = 0
			}
			if p.End < start {
				continue
			}
			item.Name, item.Importance = p.Name, p.Importance
			item.Judged++
			total += p.Score
			if p.Met {
				item.Hits++
			}
		}
		if item.Judged == 0 {
			continue
		}
		item.Score = int(math.Round(float64(total) / float64(item.Judged)))
		item.Met = item.Hits == item.Judged
		item.Streak = streak
		w := importanceWeight[item.Importance]
		weight, weighted = weight+w, weighted+w*float64(item.Score)
		recap.Items = append(recap.Items, item)
		recap.Total++
		if item.Met {
			recap.Met++
		}
	}
	if weight > 0 {
		recap.Score = int(math.Round(weighted / weight))
	}
	return recap
}

func rankItems(r *Recap) {
	pick := func(keep func(RecapItem) bool, less func(a, b RecapItem) bool) []RecapItem {
		out := []RecapItem{}
		for _, item := range r.Items {
			if keep(item) {
				out = append(out, item)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
		return out[:min(3, len(out))]
	}
	r.Wins = pick(func(i RecapItem) bool { return i.Met }, func(a, b RecapItem) bool {
		if importanceWeight[a.Importance] != importanceWeight[b.Importance] {
			return importanceWeight[a.Importance] > importanceWeight[b.Importance]
		}
		return a.Streak > b.Streak
	})
	r.Watch = pick(func(i RecapItem) bool { return !i.Met }, func(a, b RecapItem) bool { return a.Score < b.Score })
	r.Improved = pick(func(i RecapItem) bool { return i.Delta != nil && *i.Delta > 0 }, func(a, b RecapItem) bool { return *a.Delta > *b.Delta })
	var best *RecapItem
	for i := range r.Items {
		item := &r.Items[i]
		if best == nil || item.Streak > best.Streak || (item.Streak == best.Streak && item.Score > best.Score) {
			best = item
		}
	}
	if best == nil {
		return
	}
	if best.Streak >= 2 {
		r.Signature = &RecapFact{Kind: "streak", Name: best.Name, Value: best.Streak, Cadence: best.Cadence}
	} else {
		r.Signature = &RecapFact{Kind: "best", Name: best.Name, Value: best.Score, Cadence: best.Cadence}
	}
}

func (s *Store) Reflection(cadence, start string) (Reflection, error) {
	r := Reflection{Choices: map[string]string{}}
	var choices string
	err := s.db.QueryRow(`SELECT worked, blocked, note, choices FROM recap_reflections WHERE cadence = ? AND period_start = ?`,
		cadence, start).Scan(&r.Worked, &r.Blocked, &r.Note, &choices)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	r.Saved = true
	_ = json.Unmarshal([]byte(choices), &r.Choices)
	return r, nil
}

var reflectionChoices = map[string]bool{"keep": true, "adjust": true, "pause": true}

func (s *Store) SaveReflection(cadence, start string, r Reflection) error {
	if cadenceRank(cadence) > 3 || !validISODate(start) {
		return errors.New("récap invalide")
	}
	for _, field := range []*string{&r.Worked, &r.Blocked, &r.Note} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > 1000 {
			return errors.New("réflexion trop longue (1000 caractères max)")
		}
	}
	for key, choice := range r.Choices {
		if !reflectionChoices[choice] {
			delete(r.Choices, key)
		}
	}
	choices, err := json.Marshal(r.Choices)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO recap_reflections (cadence, period_start, worked, blocked, note, choices) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(cadence, period_start) DO UPDATE SET worked = excluded.worked, blocked = excluded.blocked,
note = excluded.note, choices = excluded.choices, updated_at = CURRENT_TIMESTAMP`, cadence, start, r.Worked, r.Blocked, r.Note, string(choices))
	return err
}

// ---------- Sources for the form ----------

type objectiveSource struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
	Kind string `json:"kind"`
	// Suggested is the mean of the last 14 recorded values, the default trend
	// starting point. From, To and Count describe that window.
	Suggested      *float64 `json:"suggested"`
	SuggestedFrom  string   `json:"suggestedFrom"`
	SuggestedTo    string   `json:"suggestedTo"`
	SuggestedCount int      `json:"suggestedCount"`
}

func (s *Store) ObjectiveSources(today string) ([]objectiveSource, []objectiveSource, error) {
	habits, measurements := []objectiveSource{}, []objectiveSource{}
	rows, err := s.db.Query(`SELECT id, name FROM habits WHERE active_until IS NULL OR active_until >= ? ORDER BY position, id`, today)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var src objectiveSource
		if err := rows.Scan(&src.ID, &src.Name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		src.Kind = "habit"
		habits = append(habits, src)
	}
	rows.Close()
	active, err := s.ActiveMeasurements()
	if err != nil {
		return nil, nil, err
	}
	for _, m := range active {
		src := objectiveSource{ID: m.ID, Name: m.Name, Unit: m.Unit, Kind: m.Kind}
		values, err := s.db.Query(`SELECT day_date, value FROM measurement_values WHERE measurement_id = ? AND day_date <= ?
ORDER BY day_date DESC LIMIT 14`, m.ID, today)
		if err != nil {
			return nil, nil, err
		}
		var sum float64
		for values.Next() {
			var date string
			var value float64
			if err := values.Scan(&date, &value); err != nil {
				values.Close()
				return nil, nil, err
			}
			if src.SuggestedCount == 0 {
				src.SuggestedTo = date
			}
			src.SuggestedFrom = date
			src.SuggestedCount++
			sum += value
		}
		values.Close()
		if src.SuggestedCount > 0 {
			avg := math.Round(sum/float64(src.SuggestedCount)*100) / 100
			src.Suggested = &avg
		}
		measurements = append(measurements, src)
	}
	return habits, measurements, nil
}
