package main

import "testing"

func TestDayPageDateLabels(t *testing.T) {
	for _, test := range []struct {
		date, today, label, eyebrow string
	}{
		{"2026-11-27", "2026-11-27", "vendredi 27 novembre", "Aujourd’hui"},
		{"2026-11-26", "2026-11-27", "jeudi 26 novembre", "Hier"},
		{"2026-11-01", "2026-11-27", "dimanche 1er novembre", "2026"},
	} {
		page := dayPage{Day: Day{Date: test.date}, Today: test.today}
		if got := page.DateLabel(); got != test.label {
			t.Errorf("DateLabel(%s) = %q, want %q", test.date, got, test.label)
		}
		if got := page.DateEyebrow(); got != test.eyebrow {
			t.Errorf("DateEyebrow(%s) = %q, want %q", test.date, got, test.eyebrow)
		}
	}
}

func TestCalendarCellLabel(t *testing.T) {
	for _, test := range []struct {
		cell calendarCell
		want string
	}{
		{calendarCell{Date: "2026-11-27", Status: "complete", Today: true, Score: 80}, "Aujourd’hui, vendredi 27 novembre, 80 % des objectifs, complète"},
		{calendarCell{Date: "2026-11-02", Status: "partial", Score: 0}, "lundi 2 novembre, 0 % des objectifs, échelles incomplètes"},
		{calendarCell{Date: "2026-11-03", Status: "missing", Score: -1}, "mardi 3 novembre, non enregistrée"},
	} {
		if got := test.cell.Label(); got != test.want {
			t.Errorf("Label() = %q, want %q", got, test.want)
		}
	}
}
