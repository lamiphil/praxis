package main

import (
	"database/sql"
	"time"
)

// Habit frequency. A goal (counts = 1) is judged per calendar period: every
// day, every Monday-to-Sunday week, or every calendar month, and reached when
// it was done at least Target times in that period. A suivi (counts = 0) has
// no goal: it never enters scores or streaks.
const (
	PeriodDay   = "day"
	PeriodWeek  = "week"
	PeriodMonth = "month"
)

func validPeriod(p string) bool { return p == PeriodDay || p == PeriodWeek || p == PeriodMonth }

// maxTarget is the most times a habit can be done in one period (one tick a day).
func maxTarget(period string) int {
	switch period {
	case PeriodWeek:
		return 7
	case PeriodMonth:
		return 31
	}
	return 1
}

// periodBounds returns the first and last ISO date of the calendar period
// holding date. Weeks start on Monday.
func periodBounds(date, period string) (string, string) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date, date
	}
	switch period {
	case PeriodWeek:
		monday := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
		return monday.Format("2006-01-02"), monday.AddDate(0, 0, 6).Format("2006-01-02")
	case PeriodMonth:
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		return first.Format("2006-01-02"), first.AddDate(0, 1, -1).Format("2006-01-02")
	}
	return date, date
}

func addDays(date string, n int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

// GoalStat summarizes one goal for Tendances. Rate is -1 when no period can
// be judged yet. Current is the number of ticks in the ongoing period.
type GoalStat struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CategoryID *int64 `json:"categoryId"`
	Period     string `json:"period"`
	Target     int    `json:"target"`
	Reached    int    `json:"reached"`
	Judged     int    `json:"judged"`
	Rate       int    `json:"rate"`
	Streak     int    `json:"streak"`
	Current    int    `json:"current"`
}

// FollowStat counts how often a suivi happened on saved days of the range.
type FollowStat struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CategoryID *int64 `json:"categoryId"`
	Done       int    `json:"done"`
	Saved      int    `json:"saved"`
}

type habitHistory struct {
	Habit
	done map[string]bool
}

// GoalReport computes goal and suivi statistics for habits active today,
// over [from, today]. Streaks look at the whole history. The ongoing period
// (today, this week, this month) only counts once it is reached, so it never
// breaks a streak or lowers a rate before it ends.
func (s *Store) GoalReport(from, today string) ([]GoalStat, []FollowStat, error) {
	habits, err := s.historyOfActive(today)
	if err != nil {
		return nil, nil, err
	}
	saved, err := s.savedDays()
	if err != nil {
		return nil, nil, err
	}
	goals := []GoalStat{}
	follows := []FollowStat{}
	for _, h := range habits {
		start := from
		if h.ActiveFrom > start {
			start = h.ActiveFrom
		}
		if h.Suivi {
			f := FollowStat{ID: h.ID, Name: h.Name, CategoryID: h.CategoryID}
			for d := start; d <= today; d = addDays(d, 1) {
				if saved[d] {
					f.Saved++
					if h.done[d] {
						f.Done++
					}
				}
			}
			follows = append(follows, f)
			continue
		}
		goals = append(goals, judgeGoal(h, start, today, saved))
	}
	return goals, follows, nil
}

func judgeGoal(h habitHistory, start, today string, saved map[string]bool) GoalStat {
	g := GoalStat{ID: h.ID, Name: h.Name, CategoryID: h.CategoryID, Period: h.Period, Target: h.Target, Rate: -1}
	countIn := func(first, last string) int {
		n := 0
		for d := first; d <= last; d = addDays(d, 1) {
			if h.done[d] {
				n++
			}
		}
		return n
	}
	if h.Period == PeriodDay {
		for d := start; d <= today; d = addDays(d, 1) {
			if !saved[d] || (d == today && !h.done[d]) {
				continue
			}
			g.Judged++
			if h.done[d] {
				g.Reached++
			}
		}
		if h.done[today] {
			g.Current = 1
		}
		d := today
		if !h.done[d] {
			d = addDays(d, -1)
		}
		for d >= h.ActiveFrom && h.done[d] {
			g.Streak++
			d = addDays(d, -1)
		}
	} else {
		curFirst, curLast := periodBounds(today, h.Period)
		g.Current = countIn(curFirst, today)
		for first, last := periodBounds(start, h.Period); first <= today; first, last = periodBounds(addDays(last, 1), h.Period) {
			reached := countIn(first, last) >= h.Target
			if last >= today && !reached {
				continue // ongoing and not reached yet: not judged
			}
			g.Judged++
			if reached {
				g.Reached++
			}
		}
		activeFirst, _ := periodBounds(h.ActiveFrom, h.Period)
		first, last := curFirst, curLast
		if countIn(first, last) < h.Target {
			first, last = periodBounds(addDays(first, -1), h.Period)
		}
		for first >= activeFirst && countIn(first, last) >= h.Target {
			g.Streak++
			first, last = periodBounds(addDays(first, -1), h.Period)
		}
	}
	if g.Judged > 0 {
		g.Rate = (100*g.Reached + g.Judged/2) / g.Judged
	}
	return g
}

// historyOfActive loads habits active today with every date they were done.
func (s *Store) historyOfActive(today string) ([]habitHistory, error) {
	all, err := s.Habits()
	if err != nil {
		return nil, err
	}
	var out []habitHistory
	index := map[int64]int{}
	for _, h := range all {
		if h.ActiveFrom > today || (h.ActiveUntil != "" && h.ActiveUntil < today) {
			continue
		}
		index[h.ID] = len(out)
		out = append(out, habitHistory{Habit: h, done: map[string]bool{}})
	}
	rows, err := s.db.Query("SELECT habit_id, day_date FROM habit_values WHERE done = 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var date string
		if err := rows.Scan(&id, &date); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			out[i].done[date] = true
		}
	}
	return out, rows.Err()
}

func (s *Store) savedDays() (map[string]bool, error) {
	rows, err := s.db.Query("SELECT date FROM days")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saved := map[string]bool{}
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			return nil, err
		}
		saved[date] = true
	}
	return saved, rows.Err()
}

// periodDone counts ticks of a habit in [first, last], the given date excluded,
// so Journée can add its own (unsaved) checkbox on top.
func periodDone(q interface {
	QueryRow(string, ...any) *sql.Row
}, habitID int64, first, last, except string) (int, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM habit_values
WHERE habit_id = ? AND done = 1 AND day_date BETWEEN ? AND ? AND day_date <> ?`, habitID, first, last, except).Scan(&n)
	return n, err
}
