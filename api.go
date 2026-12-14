package main

// JSON API and shell for the React app in web/, built into static/app/ and
// served under /app/. The HTML pages stay until every page is migrated.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// apiAuth answers 401 instead of redirecting, so fetch can tell an expired
// session from a successful call.
func (a *App) apiAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.authenticated(r) {
			writeJSONError(w, http.StatusUnauthorized, "session expirée")
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// spaShell serves the same index.html for every /app/ route; the client
// router picks the page.
// appRedirect keeps links from the /app/ preview working after the cutover.
func appRedirect(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimPrefix(r.URL.Path, "/app")
	if target == "/" {
		target = "/day"
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
}

func (a *App) spaShell(w http.ResponseWriter, _ *http.Request) {
	data, err := fs.ReadFile(assets, "static/app/index.html")
	if err != nil {
		http.Error(w, "application non construite", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

type apiWeekDay struct {
	Date     string `json:"date"`
	Letter   string `json:"letter"`
	Number   string `json:"number"`
	Label    string `json:"label"`
	Saved    bool   `json:"saved"`
	Selected bool   `json:"selected"`
	Today    bool   `json:"today"`
	Future   bool   `json:"future"`
}

var frenchWeekdayLetters = [...]string{"D", "L", "M", "M", "J", "V", "S"}

// weekOf returns the Monday-to-Sunday week that holds date.
func (a *App) weekOf(date, today string) ([]apiWeekDay, error) {
	t, err := time.ParseInLocation("2006-01-02", date, a.location)
	if err != nil {
		return nil, err
	}
	monday := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
	statuses, err := a.store.DayStatuses(monday.Format("2006-01-02"), monday.AddDate(0, 0, 6).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	week := make([]apiWeekDay, 0, 7)
	for i := 0; i < 7; i++ {
		d := monday.AddDate(0, 0, i)
		iso := d.Format("2006-01-02")
		saved := statuses[iso].Saved
		label := frenchWeekdays[d.Weekday()] + " " + frenchDayMonth(d)
		if saved {
			label += ", enregistrée"
		}
		week = append(week, apiWeekDay{
			Date: iso, Letter: frenchWeekdayLetters[d.Weekday()], Number: strconv.Itoa(d.Day()), Label: label,
			Saved: saved, Selected: iso == date, Today: iso == today, Future: iso > today,
		})
	}
	return week, nil
}

type apiHabit struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Criterion  string `json:"criterion"`
	Done       bool   `json:"done"`
	CategoryID *int64 `json:"categoryId"`
	Suivi      bool   `json:"suivi"`
	Period     string `json:"period"`
	Target     int    `json:"target"`
	PeriodDone int    `json:"periodDone"`
	Hidden     bool   `json:"hidden"`
}

type apiScaleOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Numbers stay strings, formatted by the server like the HTML page, so the
// client never re-implements precision rules.
type apiMeasurement struct {
	ID             int64            `json:"id"`
	Name           string           `json:"name"`
	Unit           string           `json:"unit"`
	Hint           string           `json:"hint"`
	IsScale        bool             `json:"isScale"`
	Scale          []apiScaleOption `json:"scale"`
	ScaleDirection string           `json:"scaleDirection"`
	Step           string           `json:"step"`
	Min            string           `json:"min"`
	Max            string           `json:"max"`
	TargetMin      string           `json:"targetMin"`
	TargetMax      string           `json:"targetMax"`
	TargetLabel    string           `json:"targetLabel"`
	Default        string           `json:"default"`
	Value          string           `json:"value"`
	CategoryID     *int64           `json:"categoryId"`
	Hidden         bool             `json:"hidden"`
}

type apiDayResponse struct {
	Date         string           `json:"date"`
	Today        string           `json:"today"`
	Previous     string           `json:"previous"`
	Next         string           `json:"next"`
	CanGoNext    bool             `json:"canGoNext"`
	Eyebrow      string           `json:"eyebrow"`
	Label        string           `json:"label"`
	Saved        bool             `json:"saved"`
	Habits       []apiHabit       `json:"habits"`
	Measurements []apiMeasurement `json:"measurements"`
	Week         []apiWeekDay     `json:"week"`
	Categories   []Category       `json:"categories"`
}

func (a *App) apiDay(w http.ResponseWriter, r *http.Request) {
	page, status, err := a.buildDayPage(r.URL.Query().Get("date"))
	if err != nil {
		a.serverError(w, err)
		return
	}
	if status != 0 {
		writeJSONError(w, status, "date invalide")
		return
	}
	week, err := a.weekOf(page.Day.Date, page.Today)
	if err != nil {
		a.serverError(w, err)
		return
	}
	categories, err := a.store.Categories()
	if err != nil {
		a.serverError(w, err)
		return
	}
	out := apiDayResponse{
		Date: page.Day.Date, Today: page.Today, Previous: page.Previous, Next: page.Next, CanGoNext: page.CanGoNext,
		Eyebrow: page.DateEyebrow(), Label: page.DateLabel(), Saved: page.Day.Saved,
		Habits: []apiHabit{}, Measurements: []apiMeasurement{}, Week: week, Categories: categories,
	}
	for _, h := range page.VisibleHabits() {
		out.Habits = append(out.Habits, apiHabit{
			ID: h.ID, Name: h.Name, Criterion: h.Criterion, Done: h.Done,
			CategoryID: h.CategoryID, Suivi: h.Suivi, Period: h.Period, Target: h.Target, PeriodDone: h.PeriodDone, Hidden: h.Hidden,
		})
	}
	for _, m := range page.Measurements {
		item := apiMeasurement{
			ID: m.ID, Name: m.Name, Unit: m.Unit, Hint: m.Hint, IsScale: m.IsScale, Scale: []apiScaleOption{}, ScaleDirection: m.ScaleDirection,
			Step: m.Step, Min: m.Min, Max: m.Max, TargetMin: m.TargetMin, TargetMax: m.TargetMax,
			TargetLabel: m.TargetLabel, Value: m.Value, CategoryID: m.CategoryID, Hidden: m.Hidden,
		}
		if m.HasDefault {
			item.Default = m.DefaultValue
		}
		for _, option := range m.Scale {
			item.Scale = append(item.Scale, apiScaleOption{Value: option.Value, Label: option.Label})
		}
		out.Measurements = append(out.Measurements, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// apiSaveDay takes the same form body as POST /day and answers 204.
func (a *App) apiSaveDay(w http.ResponseWriter, r *http.Request) {
	if _, err := a.saveDayForm(r); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// formAction is the body of a form POST handler.
type formAction func(r *http.Request) error

// apiForm adapts an action for the JSON API: 400 JSON error or 204.
func apiForm(action formAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := action(r); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *App) apiCalendar(w http.ResponseWriter, r *http.Request) {
	page, status, err := a.buildCalendar(r.URL.Query().Get("month"))
	if err != nil {
		a.serverError(w, err)
		return
	}
	if status != 0 {
		writeJSONError(w, status, "mois invalide")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

type apiTrendsResponse struct {
	trendsPage
	Data trendData `json:"data"`
}

func (a *App) apiTrends(w http.ResponseWriter, r *http.Request) {
	page, data, err := a.buildTrends(r.URL.Query().Get("range"), r.URL.Query().Get("archived") == "1")
	if err != nil {
		a.serverError(w, err)
		return
	}
	if page.Summaries == nil {
		page.Summaries = []trendSummary{}
	}
	if page.Goals == nil {
		page.Goals = []GoalStat{}
	}
	if page.Follows == nil {
		page.Follows = []FollowStat{}
	}
	if data.Measurements == nil {
		data.Measurements = []trendMeasurement{}
	}
	writeJSON(w, http.StatusOK, apiTrendsResponse{trendsPage: page, Data: data})
}

func (a *App) apiSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, settingsPage{PushAvailable: a.pushConfigured(), VAPIDPublicKey: a.vapidPublicKey})
}

func (a *App) apiHabits(w http.ResponseWriter, _ *http.Request) {
	page, err := a.buildHabits()
	if err != nil {
		a.serverError(w, err)
		return
	}
	if page.Habits == nil {
		page.Habits = []Habit{}
	}
	if page.LinkCandidates == nil {
		page.LinkCandidates = []derivedCandidate{}
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *App) apiMeasurements(w http.ResponseWriter, _ *http.Request) {
	page, err := a.buildMeasurements()
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *App) apiScales(w http.ResponseWriter, _ *http.Request) {
	page, err := a.buildScales()
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

type categoriesPage struct {
	Categories []Category `json:"categories"`
	Colors     []string   `json:"colors"`
}

func (a *App) apiCategories(w http.ResponseWriter, _ *http.Request) {
	categories, err := a.store.Categories()
	if err != nil {
		a.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, categoriesPage{Categories: categories, Colors: categoryColors})
}

// apiSaveCategory answers the id, so a sheet can create a category and
// select it at once.
func (a *App) apiSaveCategory(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSONError(w, http.StatusBadRequest, "requête invalide")
		return
	}
	id, err := optionalInt64(r.FormValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	saved, err := a.store.SaveCategory(Category{ID: id, Name: r.FormValue("name"), Emoji: r.FormValue("emoji"), Color: r.FormValue("color")})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": saved})
}

func (a *App) deleteCategoryAction(r *http.Request) error {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return errors.New("id manquant")
	}
	return a.store.DeleteCategory(id)
}

func (a *App) reorderCategoriesAction(r *http.Request) error {
	ids, err := parseOrder(r)
	if err != nil {
		return err
	}
	return a.store.ReorderCategories(ids)
}

// parseCategoryID reads the optional category_id field; blank means none.
func parseCategoryID(r *http.Request) (*int64, error) {
	raw := strings.TrimSpace(r.FormValue("category_id"))
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, errors.New("catégorie invalide")
	}
	return &id, nil
}

// frequencyLabel is the short French label of a goal's frequency.
func frequencyLabel(period string, target int) string {
	switch period {
	case PeriodWeek:
		return strconv.Itoa(target) + "×/semaine"
	case PeriodMonth:
		return strconv.Itoa(target) + "×/mois"
	}
	return "chaque jour"
}
