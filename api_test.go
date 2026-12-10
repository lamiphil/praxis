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
	// The shell itself still redirects like any page.
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/app/day", nil))
	if response.Code != http.StatusSeeOther {
		t.Fatalf("GET /app/day without session = %d, want 303", response.Code)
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
		"date": {"2026-11-15"}, "rating": {"8"}, "habit": {strconv.FormatInt(habit, 10)},
	})
	if response.Code != http.StatusNoContent {
		t.Fatalf("POST /api/day = %d: %s", response.Code, response.Body.String())
	}

	day = decodeDay(t, serve(t, mux, http.MethodGet, "/api/day?date=2026-11-15", nil))
	if !day.Saved || day.Rating == nil || *day.Rating != 8 || !day.Habits[0].Done || day.Habits[1].Done || !day.Week[6].Saved {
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
		{"date": {"2026-11-15"}, "rating": {"4"}},
		{"date": {"2026-11-15"}, "habit": {"x"}},
	} {
		response := serve(t, mux, http.MethodPost, "/api/day", form)
		if response.Code != http.StatusBadRequest || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("POST %v = %d %q, want JSON 400", form, response.Code, response.Header().Get("Content-Type"))
		}
	}
}
