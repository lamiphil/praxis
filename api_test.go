package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestAPIAnswers401WithoutSession(t *testing.T) {
	_, mux := testApp(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, "/api/day", nil))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s /api/day without session = %d, want 401", method, response.Code)
		}
	}
	// Pages serve the app shell, so they still redirect to the login page.
	for _, page := range []string{"/", "/day", "/calendar", "/trends", "/settings", "/habits", "/measurements", "/scales"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, page, nil))
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
			t.Fatalf("GET %s without session = %d %q, want 303 to /login", page, response.Code, response.Header().Get("Location"))
		}
	}
}

func decodeDay(t *testing.T, response *httptest.ResponseRecorder) apiDayResponse {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("GET /api/day = %d: %s", response.Code, response.Body.String())
	}
	var day apiDayResponse
	if err := json.NewDecoder(response.Body).Decode(&day); err != nil {
		t.Fatal(err)
	}
	return day
}

func TestAPIDayLoadAndSave(t *testing.T) {
	_, mux := testApp(t)
	day := decodeDay(t, serve(t, mux, http.MethodGet, "/api/day", nil))
	if day.Date != "2026-11-15" || day.Today != "2026-11-15" || day.CanGoNext || day.Saved {
		t.Fatalf("unexpected day header: %+v", day)
	}
	if len(day.Habits) != 2 || len(day.Week) != 7 || day.Measurements == nil {
		t.Fatalf("habits=%d week=%d measurements=%v", len(day.Habits), len(day.Week), day.Measurements)
	}
	// 2026-11-15 is a Sunday: the week runs Monday 9 to Sunday 15.
	if day.Week[0].Date != "2026-11-09" || !day.Week[6].Selected || !day.Week[6].Today {
		t.Fatalf("unexpected week: %+v", day.Week)
	}

	habit := day.Habits[0].ID
	response := serve(t, mux, http.MethodPost, "/api/day", url.Values{
		"date": {"2026-11-15"}, "habit": {strconv.FormatInt(habit, 10)},
	})
	if response.Code != http.StatusNoContent {
		t.Fatalf("POST /api/day = %d: %s", response.Code, response.Body.String())
	}

	day = decodeDay(t, serve(t, mux, http.MethodGet, "/api/day?date=2026-11-15", nil))
	if !day.Saved || !day.Habits[0].Done || day.Habits[1].Done || !day.Week[6].Saved {
		t.Fatalf("save not reflected: %+v", day)
	}
}

func TestAPIDayRejectsBadInput(t *testing.T) {
	_, mux := testApp(t)
	for _, path := range []string{"/api/day?date=2026-11-16", "/api/day?date=demain"} {
		if response := serve(t, mux, http.MethodGet, path, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("GET %s = %d, want 400", path, response.Code)
		}
	}
	for _, form := range []url.Values{
		{"date": {"2026-11-16"}},
		{"date": {"2026-11-15"}, "measurement": {"x"}},
		{"date": {"2026-11-15"}, "habit": {"x"}},
	} {
		response := serve(t, mux, http.MethodPost, "/api/day", form)
		if response.Code != http.StatusBadRequest || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("POST %v = %d %q, want JSON 400", form, response.Code, response.Header().Get("Content-Type"))
		}
	}
}

func decodeJSON[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	var out T
	if err := json.NewDecoder(response.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAPICalendar(t *testing.T) {
	_, mux := testApp(t)
	month := decodeJSON[calendarPage](t, serve(t, mux, http.MethodGet, "/api/calendar", nil))
	// November 2026 starts on a Sunday: six blank cells, then the 1st.
	if month.Month != "2026-11" || month.CanGoNext || month.Previous != "2026-10" || len(month.Cells)%7 != 0 {
		t.Fatalf("unexpected month: %+v", month)
	}
	if month.Cells[6].Date != "2026-11-01" || month.Cells[6].AriaLabel == "" || month.Cells[5].Date != "" {
		t.Fatalf("unexpected first cells: %+v", month.Cells[:7])
	}
	if old := decodeJSON[calendarPage](t, serve(t, mux, http.MethodGet, "/api/calendar?month=2026-10", nil)); !old.CanGoNext {
		t.Fatal("October should allow going to November")
	}
	for _, path := range []string{"/api/calendar?month=2026-13", "/api/calendar?month=2026-1"} {
		if response := serve(t, mux, http.MethodGet, path, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("GET %s = %d, want 400", path, response.Code)
		}
	}
}

func TestAPITrendsAndSettings(t *testing.T) {
	_, mux := testApp(t)
	trends := decodeJSON[apiTrendsResponse](t, serve(t, mux, http.MethodGet, "/api/trends?range=7", nil))
	if trends.Range != 7 || len(trends.Data.Dates) != 7 || trends.Summaries == nil || len(trends.Ranges) != 3 {
		t.Fatalf("unexpected trends: %+v", trends)
	}
	settings := decodeJSON[settingsPage](t, serve(t, mux, http.MethodGet, "/api/settings", nil))
	if settings.PushAvailable {
		t.Fatal("push must be unavailable without VAPID keys")
	}
}

func TestAPIHabitActions(t *testing.T) {
	_, mux := testApp(t)
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		return serve(t, mux, http.MethodPost, path, form)
	}
	if r := post("/api/habits", url.Values{"name": {"Marcher"}, "active_from": {"2026-11-15"}, "position": {"3"}}); r.Code != http.StatusNoContent {
		t.Fatalf("create = %d: %s", r.Code, r.Body.String())
	}
	page := decodeJSON[habitsPage](t, serve(t, mux, http.MethodGet, "/api/habits", nil))
	if len(page.Habits) != 3 || page.Habits[2].Name != "Marcher" || page.NextPosition != 4 {
		t.Fatalf("unexpected habits: %+v", page)
	}
	id := strconv.FormatInt(page.Habits[2].ID, 10)
	first := strconv.FormatInt(page.Habits[0].ID, 10)
	second := strconv.FormatInt(page.Habits[1].ID, 10)
	if r := post("/api/habits/reorder", url.Values{"order": {id + "," + first + "," + second}}); r.Code != http.StatusNoContent {
		t.Fatalf("reorder = %d", r.Code)
	}
	if r := post("/api/habits/archive", url.Values{"id": {id}}); r.Code != http.StatusNoContent {
		t.Fatalf("archive = %d: %s", r.Code, r.Body.String())
	}
	page = decodeJSON[habitsPage](t, serve(t, mux, http.MethodGet, "/api/habits", nil))
	if page.Habits[0].Name != "Marcher" || page.Habits[0].ActiveUntil != "2026-11-15" {
		t.Fatalf("reorder/archive not applied: %+v", page.Habits[0])
	}
	for _, bad := range []struct {
		path string
		form url.Values
	}{
		{"/api/habits", url.Values{"name": {""}, "active_from": {"2026-11-15"}}},
		{"/api/habits/reorder", url.Values{"order": {"x"}}},
		{"/api/habits/archive", url.Values{}},
	} {
		r := post(bad.path, bad.form)
		var body map[string]string
		if r.Code != http.StatusBadRequest || json.NewDecoder(r.Body).Decode(&body) != nil || body["error"] == "" {
			t.Fatalf("POST %s %v = %d, want JSON 400", bad.path, bad.form, r.Code)
		}
	}
	// The HTML form routes are gone: only the API saves.
	if r := post("/habits/reactivate", url.Values{"id": {id}}); r.Code != http.StatusMethodNotAllowed && r.Code != http.StatusNotFound {
		t.Fatalf("old HTML reactivate = %d, want 404/405", r.Code)
	}
}

func TestAPIMeasurementAndScaleActions(t *testing.T) {
	_, mux := testApp(t)
	if r := serve(t, mux, http.MethodPost, "/api/measurements", url.Values{"name": {"Eau"}, "unit": {"L"}, "step": {"0.25"}}); r.Code != http.StatusNoContent {
		t.Fatalf("create measurement = %d: %s", r.Code, r.Body.String())
	}
	if r := serve(t, mux, http.MethodPost, "/api/scales", url.Values{"name": {"Humeur"}}); r.Code != http.StatusBadRequest {
		t.Fatalf("scale without values = %d, want 400", r.Code)
	}
	if r := serve(t, mux, http.MethodPost, "/api/scales", url.Values{"name": {"Humeur"}, "scale_values": {"1, 2, 3"}, "scale_direction": {"sideways"}}); r.Code != http.StatusBadRequest {
		t.Fatalf("invalid scale direction = %d, want 400", r.Code)
	}
	if r := serve(t, mux, http.MethodPost, "/api/scales", url.Values{"name": {"Humeur"}, "scale_values": {"1, 2, 3"}, "scale_direction": {ScaleLower}}); r.Code != http.StatusNoContent {
		t.Fatalf("create scale = %d: %s", r.Code, r.Body.String())
	}
	measurements := decodeJSON[measurementsPage](t, serve(t, mux, http.MethodGet, "/api/measurements", nil))
	scales := decodeJSON[scalesPage](t, serve(t, mux, http.MethodGet, "/api/scales", nil))
	var water, mood *measurementView
	for i := range measurements.Measurements {
		if measurements.Measurements[i].Name == "Eau" {
			water = &measurements.Measurements[i]
		}
	}
	for i := range scales.Scales {
		if scales.Scales[i].Name == "Humeur" {
			mood = &scales.Scales[i]
		}
	}
	if water == nil || water.Step != "0.25" || len(water.Steps) == 0 || mood == nil || mood.ScaleList != "1, 2, 3" || mood.ScaleDirection != ScaleLower {
		t.Fatalf("unexpected lists: %+v / %+v", measurements, scales)
	}
	for _, path := range []string{"/api/measurements/delete", "/api/scales/delete"} {
		id := water.ID
		if path == "/api/scales/delete" {
			id = mood.ID
		}
		if r := serve(t, mux, http.MethodPost, path, url.Values{"id": {strconv.FormatInt(id, 10)}}); r.Code != http.StatusNoContent {
			t.Fatalf("POST %s = %d: %s", path, r.Code, r.Body.String())
		}
	}
}
